package glossary

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

var (
	scopePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	umlauts      = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")
	nonSlug      = regexp.MustCompile(`[^a-z0-9]+`)
)

// Register is the own register of a root: its records sorted by ID. Notes tell what the read
// found worth saying (no register declared, file missing); the core prints none.
type Register struct {
	Scope   string
	Records []Record
	Notes   []string
}

// Open reads the own register of the root: the scope and the file come from the `[register]`
// table of the root's `.okf.toml` (`scope`, `file` relative to the root). No table, or no file
// yet, gives an empty register and a note; a malformed table or record is an error.
func Open(root string) (*Register, error) {
	config, err := catalogue.LoadConfig(root)
	if err != nil {
		return nil, err
	}
	scope, file, err := declared(config)
	if err != nil {
		return nil, err
	}
	if file == "" {
		return &Register{Notes: []string{noRegisterNote}}, nil
	}
	data, err := os.ReadFile(filepath.Join(root, file))
	if errors.Is(err, fs.ErrNotExist) {
		return &Register{Scope: scope, Notes: []string{"register file " + file + " does not exist yet"}}, nil
	}
	if err != nil {
		return nil, err
	}
	reg, err := Read(scope, data)
	if err != nil {
		return nil, okferr.Newf(okferr.InvalidInput, "%s: %v", file, err)
	}
	return reg, nil
}

const noRegisterNote = "no register declared: the .okf.toml of the root has no [register] table"

// declared is the scope and the file (relative to the root) of the `[register]` table of a loaded
// `.okf.toml`; both are empty when the table is absent. A malformed table is an error.
func declared(config map[string]any) (scope, file string, err error) {
	table, _ := config["register"].(map[string]any)
	if table == nil {
		return "", "", nil
	}
	scope, _ = table["scope"].(string)
	file, _ = table["file"].(string)
	if !scopePattern.MatchString(scope) {
		return "", "", okferr.Newf(okferr.InvalidInput, "[register] scope %q: lowercase letters, digits and hyphens, starting with a letter", scope)
	}
	if file == "" || !filepath.IsLocal(file) {
		return "", "", okferr.Newf(okferr.InvalidInput, "[register] file %q: a path inside the root is required", file)
	}
	return scope, file, nil
}

// Read parses register data: one record per line, blank lines skipped. The records come out sorted
// by ID, equal IDs in file order. A repeated ID is no error here, so that validation can report
// it; a line that is no record of a known kind is.
func Read(scope string, data []byte) (*Register, error) {
	reg := &Register{Scope: scope}
	for n, line := range bytes.Split(data, []byte("\n")) {
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		rec, err := parseRecord(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n+1, err)
		}
		rec.Line = n + 1
		reg.Records = append(reg.Records, rec)
	}
	slices.SortStableFunc(reg.Records, func(a, b Record) int { return strings.Compare(a.ID, b.ID) })
	return reg, nil
}

// ByID returns every record with the ID: one in a valid register, several when the file holds the
// ID twice.
func (r *Register) ByID(id string) []*Record {
	i, found := slices.BinarySearchFunc(r.Records, id, func(rec Record, id string) int { return strings.Compare(rec.ID, id) })
	var out []*Record
	for ; found && i < len(r.Records) && r.Records[i].ID == id; i++ {
		out = append(out, &r.Records[i])
	}
	return out
}

// Slug is the readable part of a handle: lowercase, umlauts spelled out (ä to ae, ß to ss), accents
// dropped, every other run of non-alphanumerics one hyphen.
func Slug(name string) string {
	ascii := make([]byte, 0, len(name))
	for _, b := range []byte(norm.NFKD.String(umlauts.Replace(strings.ToLower(name)))) {
		if b < 0x80 {
			ascii = append(ascii, b)
		}
	}
	return strings.Trim(nonSlug.ReplaceAllString(string(ascii), "-"), "-")
}

// Handle forms the handle `<scope>.<trm|col>.<slug>` of an entry with this name. It is empty for a
// kind that has no name: a term reference or a tombstone.
func Handle(scope string, kind Kind, name string) string {
	switch kind {
	case KindTerm:
		return scope + ".trm." + Slug(name)
	case KindCollection, KindColRef:
		return scope + ".col." + Slug(name)
	}
	return ""
}

// HandleOf is the handle of a record of this register: the scope of the register, never the one a
// stored handle may carry, and the slug of the name.
func (r *Register) HandleOf(rec *Record) string { return Handle(r.Scope, rec.Kind, rec.Name) }

// Pointer shows what an in-register pointer (a parent or member ID) points at: the handle of a
// term, collection or collection reference, the `handle#id` target of a term reference. ok is
// false when the register holds no such entry.
func (r *Register) Pointer(id string) (shown string, ok bool) {
	for _, rec := range r.ByID(id) {
		switch rec.Kind {
		case KindTermRef:
			return rec.Target, true
		case KindTerm, KindCollection, KindColRef:
			return r.HandleOf(rec), true
		}
	}
	return "", false
}
