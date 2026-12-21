package glossary

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/okferr"
)

// Set is every register a lookup can read: the own register and the others available on the host.
// Notes name each register that was skipped and why.
type Set struct {
	Own       *Register
	Others    []*Register
	Notes     []string
	Published bool // a KC root: Others are the published copies, all of them in view

	// skips is what Notes says about the registers that were not read in full, with the reason apart
	// from the wording of the note (Impact names them as not checked).
	skips []Skip

	// The registers do not change while a Set lives (one command), so what is computed from them
	// is kept: the parent index of each register and the subtree of each referenced term.
	// Impact keeps the view of each register (viewOf) and the scopes the pointers name that the
	// host lacks (pointerGaps) the same way.
	indexes  map[*Register]*parentIndex
	refs     map[*Register]*refIndex
	origins  map[*Record]termOriginResult
	subtrees map[*Record]*subtree
	views    map[*Register]*Set
	gaps     []string
	gapsDone bool
}

// Skip is a register the set could not read in full: Reason says why, without the register's name.
type Skip struct{ Scope, Reason string }

// skip records a register that is not read at all; the note says so.
func (s *Set) skip(scope, reason string) {
	s.Notes = append(s.Notes, fmt.Sprintf("skip register '%s': %s", scope, reason))
	s.skips = append(s.skips, Skip{scope, reason})
}

// OpenAll reads the own register and the other registers available to the root (R41).
//
// A local root includes registers by scope name in `[register] include` of its `.okf.toml`; the
// `[registers]` table of the user config (`scope = "path"`, a relative path counts from the config
// file) says where each lies on this host. A KC root declares `[register.copies]` (`scope = "path"`,
// relative to the root): it reads exactly those published copies and ignores the host mapping. The
// top-level `[published]` table is the write guard of the root and has nothing to do with it.
// A register without mapping entry or file is skipped with a note, never an error.
func OpenAll(root string) (*Set, error) {
	config, err := catalogue.LoadConfig(root)
	if err != nil {
		return nil, err
	}
	own, err := openDeclared(root, config)
	if err != nil {
		return nil, err
	}
	return openOthers(root, config, own)
}

// openOthers is OpenAll for an own register that is already read.
func openOthers(root string, config map[string]any, own *Register) (*Set, error) {
	set := &Set{Own: own}
	if oldPublishedCopies(config) {
		set.Notes = append(set.Notes, "glossary copies now live in [register.copies] of .okf.toml: the .jsonl entries of [published] are ignored; move them to [register.copies] (scope = \"path\") and delete them from [published]")
	}
	if copies, ok := copiesTable(config); ok {
		set.Published = true
		if !own.Declared { // a KC root needs no register of its own
			own.Notes = nil
		}
		return set, set.addPublished(root, copies)
	}
	return set, set.addIncluded(config)
}

// oldPublishedCopies reports a top-level `[published]` table with a value that names a .jsonl file:
// the 0.3.1 spelling of the published copies. A write-guard entry (a source path) is no copy.
func oldPublishedCopies(config map[string]any) bool {
	published, _ := config["published"].(map[string]any)
	for _, v := range published {
		if file, _ := v.(string); strings.HasSuffix(file, ".jsonl") {
			return true
		}
	}
	return false
}

// copiesTable is the `[register.copies]` table of the loaded `.okf.toml`: the registers a KC root
// holds as published copies.
func copiesTable(config map[string]any) (map[string]any, bool) {
	register, _ := config["register"].(map[string]any)
	copies, ok := register["copies"].(map[string]any)
	return copies, ok
}

func (s *Set) addPublished(root string, published map[string]any) error {
	scopes := make([]string, 0, len(published))
	for scope := range published {
		scopes = append(scopes, scope)
	}
	sort.Strings(scopes)
	for _, scope := range scopes {
		file, _ := published[scope].(string)
		if !scopePattern.MatchString(scope) || file == "" || !filepath.IsLocal(file) {
			return okferr.Newf(okferr.InvalidInput, "the entry %s = %q in [register.copies] of .okf.toml is not valid: write a lowercase scope name like `softarch`, and a path that lies inside the root", scope, file)
		}
		s.add(scope, filepath.Join(root, file))
	}
	return nil
}

func (s *Set) addIncluded(config map[string]any) error {
	table, _ := config["register"].(map[string]any)
	names, _ := table["include"].([]any)
	if len(names) == 0 {
		return nil
	}
	mapping, err := hostMapping()
	if err != nil {
		return err
	}
	seen := map[string]bool{s.Own.Scope: true}
	for _, v := range names {
		scope, _ := v.(string)
		if !scopePattern.MatchString(scope) {
			return okferr.Newf(okferr.InvalidInput, "include entry %v in .okf.toml has no valid scope name: write a lowercase scope like `softarch`", v)
		}
		if seen[scope] {
			continue
		}
		seen[scope] = true
		path, mapped := mapping[scope]
		if !mapped {
			s.skip(scope, "no entry in okf.config.toml")
			continue
		}
		s.add(scope, path)
	}
	return nil
}

// add reads the register of a scope with the extension beside its file (fields of a foreign
// extension are typed and found by impact, R6); a file that is missing or unreadable skips it with
// a note. An extension the host cannot read does not skip the register: it stays with the core
// schema and a note names the extension. The own scope is no other register.
func (s *Set) add(scope, path string) {
	if scope == s.Own.Scope {
		return
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		s.skip(scope, fmt.Sprintf("file %s does not exist", path))
		return
	}
	var reg *Register
	if err == nil {
		reg, err = Read(scope, data)
	}
	if err != nil {
		s.skip(scope, fmt.Sprintf("%s: %v", path, err))
		return
	}
	if reg.Schema, err = LoadSchema(filepath.Dir(path), filepath.Base(path)); err != nil {
		var cause *fs.PathError
		if errors.As(err, &cause) {
			err = cause.Err
		}
		reason := fmt.Sprintf("extension %s cannot be read (%v): its fields are not known", ExtensionFile(filepath.Base(path)), err)
		s.Notes = append(s.Notes, fmt.Sprintf("register '%s': %s", scope, reason))
		s.skips = append(s.skips, Skip{scope, reason})
		reg.Schema = nil
	}
	if abs, err := filepath.Abs(path); err == nil { // a relative root still finds its project (ProjectRoot)
		path = abs
	}
	reg.Path = path
	s.Others = append(s.Others, reg)
}

// ProjectRoot is the project root that owns a foreign register: the nearest directory at or above
// its file whose `.okf.toml` declares the register's scope.
func ProjectRoot(reg *Register) (string, error) {
	if reg.Path == "" {
		return "", okferr.Newf(okferr.NotFound, "register %s: no source file known", reg.Scope)
	}
	start := filepath.Dir(reg.Path)
	for dir := start; ; dir = filepath.Dir(dir) {
		scope, _, ok, err := Declaration(dir)
		if err != nil {
			return "", err
		}
		if ok && scope == reg.Scope {
			return dir, nil
		}
		if dir == filepath.Dir(dir) {
			return "", okferr.Newf(okferr.NotFound, "no project above %s declares register %s", start, reg.Scope)
		}
	}
}

// hostMapping is the `[registers]` table of the user config: scope name to register path. A missing
// config file maps nothing. `~` is expanded; a relative path counts from the config file.
func hostMapping() (map[string]string, error) {
	path := catalogue.UserConfigPath()
	table, err := catalogue.ReadTOML(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, _ := table["registers"].(map[string]any)
	mapping := make(map[string]string, len(entries))
	for scope, v := range entries {
		file, ok := v.(string)
		if !ok || file == "" {
			return nil, okferr.Newf(okferr.InvalidInput, "ERROR: %s: [registers] %s must be a path", path, scope)
		}
		file = catalogue.ExpandUser(file)
		if !filepath.IsAbs(file) {
			file = filepath.Join(filepath.Dir(path), file)
		}
		mapping[scope] = file
	}
	return mapping, nil
}

// Lookup resolves a query over the registers of the set, the own register first. The own register
// answers in full. Another register answers with terms and collections only. A name, alias or
// discouraged name finds there only what the own register references (origin referenced), unless
// available is set (the unreferenced ones then have origin available, R2). An ID or a handle is
// exact and finds an entry wherever it lies. At a KC root every published register is in view. A query that names a scope, `handle#id` or a bare
// handle, reads only the register of that scope: the scope part of a handle is binding (R40).
func (s *Set) Lookup(query string, available bool) Result {
	scope := queryScope(query)
	var res Result
	for _, reg := range append([]*Register{s.Own}, s.Others...) {
		if scope != "" && reg.Scope != scope {
			continue
		}
		found := reg.Lookup(query)
		if reg == s.Own {
			res.Hits = append(res.Hits, found.Hits...)
			res.Removed = append(res.Removed, found.Removed...)
			res.Notes = append(res.Notes, found.Notes...)
			continue
		}
		for _, h := range found.Hits {
			if h.Record.Kind != KindTerm && h.Record.Kind != KindCollection {
				continue
			}
			origin, ok := s.foreignOrigin(h.Record, available || h.Match == MatchID || h.Match == MatchHandle)
			if !ok {
				continue
			}
			h.Origin = origin
			if origin == OriginReferenced {
				h.Via, h.Branch = s.referenceTo(h.Record)
			}
			res.Hits = append(res.Hits, h)
			if h.Match == MatchAvoid {
				res.Notes = append(res.Notes, discouragedNote(query, reg, h.Record))
			}
		}
		res.Removed = append(res.Removed, found.Removed...)
	}
	return res
}

// references reports whether the own register holds a term or collection reference to the record,
// or reaches it through the subtree of a term reference.
func (s *Set) references(rec *Record) bool {
	ref, _ := s.referenceTo(rec)
	return ref != nil
}

// referenceTo is the term or collection reference of the own register that brings the record,
// nil when there is none. A direct reference wins (D60: show names the direct reference); else a
// term reference counts whose origin, through a chain of references, is the record; else the
// reference whose reach `subtree` takes in a branch that holds the record, and branch is true.
func (s *Set) referenceTo(rec *Record) (ref *Record, branch bool) {
	if direct := s.directReference(rec); direct != nil || rec.Kind != KindTerm {
		return direct, false
	}
	idx := s.refIndexOf(s.Own)
	if refs := idx.byOrigin[rec]; len(refs) > 0 {
		return refs[0], false
	}
	if via := idx.viaSubtree(s)[rec]; via != nil {
		return via, true
	}
	return nil, false
}

// foreignOrigin decides whether a term or collection of another register is in view, and with which
// origin: never a draft (R5); at a KC root published; else referenced when the own register points at
// it; else available when the caller reaches the unreferenced ones (reachable). ok is false for what
// stays out of view. Lookup and Index both route through it.
func (s *Set) foreignOrigin(rec *Record, reachable bool) (origin string, ok bool) {
	switch {
	case rec.Status == StatusDraft:
		return "", false
	case s.Published:
		return OriginPublished, true
	case s.references(rec):
		return OriginReferenced, true
	case reachable:
		return OriginAvailable, true
	}
	return "", false
}
