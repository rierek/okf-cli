package glossary

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

// UseKind is the way a register or document holds an entry.
type UseKind string

// The kinds of use Impact reports.
const (
	UseParent     UseKind = "parent"    // a term whose `parents` holds the entry
	UseMember     UseKind = "member"    // a collection whose `members` holds the entry
	UseReference  UseKind = "reference" // a term or collection reference whose `target` is the entry
	UsePointer    UseKind = "pointer"   // an extension pointer field that holds the entry
	UseEnum       UseKind = "enum"      // an enumeration field of a record that holds the entry as value
	UseEnumOrigin UseKind = "enum_from" // an enumeration field of a schema extension that names the entry as origin
	UseInherited  UseKind = "inherited" // a collection that shows the term without a direct member; Route says how
	UseBlock      UseKind = "block"     // a document block that shows the entry
)

// Use is one place that uses an entry: the register that holds it, the field, the entry that holds
// it (`handle#id`, `scope#id` for an entry without a handle, the schema extension file for
// UseEnumOrigin, `path:line` for a document block) and, where the entry is reached indirectly, the
// route: through which reference, member or collection.
type Use struct {
	Register string
	Field    string
	Entry    string
	Kind     UseKind
	Route    string
}

// ImpactReport is the answer of Impact: the entry that was asked about, every use of it on the
// host, and what was not checked. Notes are warnings for the caller to show (own register notes, a
// discouraged name).
type ImpactReport struct {
	Target     Hit
	Uses       []Use
	NotChecked []string
	Notes      []string
}

// Obj is the JSON form of the report, the data of `okf glossary impact --json`.
func (r *ImpactReport) Obj() pyjson.Obj {
	uses := make([]pyjson.Obj, len(r.Uses))
	for i, u := range r.Uses {
		uses[i] = pyjson.O("register", u.Register, "field", u.Field, "entry", u.Entry, "kind", string(u.Kind), "route", u.Route)
	}
	t := r.Target
	return pyjson.O("target", pyjson.O("handle", t.Handle, "id", t.Record.ID, "scope", t.Scope, "kind", string(t.Record.Kind)),
		"uses", uses, "not_checked", slices.Clone(r.NotChecked))
}

// Impact answers "who uses this?" (R6, D51, D67, D70, D82). query is a handle (`handle#id` too), an
// ID or a name of a term, collection, term reference or collection reference; it must name exactly
// one entry over the registers the host gives (several are an error that lists every hit). The
// uses are looked for in the own register, the included ones and every register the user config
// maps (at a KC root: every published register), each read as it stands:
//   - pointers: parents, collection members, the target of a reference, extension pointer fields
//     and the values of enumeration fields, also where they run through a reference;
//   - enumeration fields of a schema extension that name the entry as their origin;
//   - collections that show a term without holding it as member (inherited membership, D26), with
//     the route: a descendant of a member, a nested collection, a term reference, or for a collection
//     reference a member of the origin collection or an own child of a term it reaches;
//   - document blocks of the root that show the entry.
//
// A register that merely reaches a term through a `subtree` reference is no use: only what that
// register does with it is (D82). A foreign draft is no member where it is invisible (R5).
// NotChecked names what was not looked at: registers the host does not give and documents of other
// roots. A fresh Set per call; this is the one function OKFT-fydp and OKFT-q4y5 consume.
func Impact(root, query string) (*ImpactReport, error) {
	set, err := OpenAll(root)
	if err != nil {
		return nil, err
	}
	if err := set.addMapped(); err != nil {
		return nil, err
	}
	return set.impact(root, query)
}

// addMapped reads the registers the user config maps that the set does not hold yet: impact looks
// at everything on the host (D51), not only at what the root includes. One the host cannot read
// is skipped with a note; one that OpenAll already skipped keeps its note.
func (s *Set) addMapped() error {
	if s.Published { // a KC root reads exactly its published copies
		return nil
	}
	mapping, err := hostMapping()
	if err != nil {
		return err
	}
	for _, scope := range slices.Sorted(maps.Keys(mapping)) {
		if !scopePattern.MatchString(scope) || s.register(scope) != nil ||
			slices.ContainsFunc(s.Notes, func(n string) bool { return strings.HasPrefix(n, "skip register '"+scope+"':") }) {
			continue
		}
		s.add(scope, mapping[scope])
	}
	return nil
}

// held are the registers the set reads, the own one first when the root has one.
func (s *Set) held() []*Register {
	var out []*Register
	if s.Own.Declared || s.Own.Scope != "" {
		out = append(out, s.Own)
	}
	return append(out, s.Others...)
}

// viewFrom is the set as the register x sees it: x is the own register, every other held register
// an other one. Membership and visibility are computed per register, as each author sees them.
func (s *Set) viewFrom(x *Register) *Set {
	v := &Set{Own: x, Notes: s.Notes, Published: s.Published}
	for _, r := range s.held() {
		if r != x {
			v.Others = append(v.Others, r)
		}
	}
	return v
}

func (s *Set) impact(root, query string) (*ImpactReport, error) {
	res := s.Lookup(query, true)
	hits := s.mergeReferencePairs(res.Hits, false)
	switch {
	case len(hits) == 0 && len(res.Removed) > 0:
		return nil, okferr.Newf(okferr.NotFound, "%q is a removed entry", query)
	case len(hits) == 0:
		return nil, okferr.Newf(okferr.NotFound, "no entry %q in the registers of this host", query)
	case len(hits) > 1:
		return nil, okferr.Newf(okferr.InvalidInput, "%q is ambiguous: %s", query, strings.Join(hitNames(hits), ", "))
	}
	rep := &ImpactReport{Target: hits[0], Uses: []Use{}, Notes: slices.Concat(s.Own.Notes, res.Notes)}
	direct := map[string]bool{} // collections with a member use: `register#entry`
	regs := s.held()
	for _, reg := range regs {
		for _, u := range s.pointerUses(reg, rep.Target) {
			rep.Uses = append(rep.Uses, u)
			if u.Kind == UseMember {
				direct[u.Register+"#"+u.Entry] = true
			}
		}
	}
	for _, reg := range regs {
		rep.Uses = append(rep.Uses, s.enumOriginUses(reg, rep.Target)...)
	}
	rep.Uses = append(rep.Uses, s.inheritedUses(rep.Target, direct)...)
	blockUses, blockNotes, err := s.blockUses(root, rep.Target)
	if err != nil {
		return nil, err
	}
	rep.Uses = append(rep.Uses, blockUses...)
	rep.NotChecked = s.notChecked(blockNotes)
	return rep, nil
}

// pointerUses are the uses of the target by the records of reg: every pointer, enumeration value
// and reference target that names it, directly or through a reference of that register.
func (s *Set) pointerUses(reg *Register, target Hit) []Use {
	var out []Use
	for i := range reg.Records {
		rec := &reg.Records[i]
		if rec.Kind == KindRemoved || rec == target.Record {
			continue
		}
		reg.eachPointer(rec, func(f Field, v string) {
			treg, id := s.pointee(reg, f, v)
			if treg == nil {
				return
			}
			via, ok := s.reaches(treg, id, target.Record)
			if !ok {
				return
			}
			u := Use{Register: reg.Scope, Field: f.Name, Entry: recName(rec), Kind: useKind(f)}
			if via != nil {
				u.Route = "through " + refWords(via)
			}
			out = append(out, u)
		})
	}
	return out
}

// eachPointer calls fn with the field and the value of every pointer the record holds: the core
// pointers (parents, members, a reference's target), extension pointer fields and the values of
// enumeration fields.
func (r *Register) eachPointer(rec *Record, fn func(f Field, value string)) {
	r.mapPointers(*rec, func(Field) bool { return true }, func(f Field, v string) string {
		fn(f, v)
		return v
	})
	for _, f := range r.schema().Kinds[rec.Kind] {
		switch {
		case f.Ext && f.Type == "enum":
			if v, ok := rec.Extra[f.Name].(string); ok {
				fn(f, v)
			}
		case !f.Ext && f.Name == "parents":
			for _, v := range rec.Parents {
				fn(f, v)
			}
		case !f.Ext && f.Name == "members":
			for _, v := range rec.Members {
				fn(f, v)
			}
		}
	}
}

// pointee is the register and ID a pointer value of a field of reg names: a register-scope pointer
// is an ID of reg, any other (a foreign pointer, an enumeration value) is `handle#id` and names the
// register by its scope. nil when the set does not hold it or the value is no pointer.
func (s *Set) pointee(reg *Register, f Field, value string) (*Register, string) {
	if f.Scope == "register" {
		return reg, value
	}
	if m := pointer.FindStringSubmatch(value); m != nil {
		return s.register(m[1]), m[2]
	}
	return nil, ""
}

// reaches reports whether the entry with this ID in reg is the target. A term reference whose
// origin is the target is too (via names it): a pointer to the reference is a pointer to the term;
// likewise a collection reference and its collection.
func (s *Set) reaches(reg *Register, id string, target *Record) (via *Record, ok bool) {
	for _, rec := range reg.ByID(id) {
		switch {
		case rec == target:
			return nil, true
		case rec.Kind == KindTermRef && target.Kind == KindTerm:
			if origin, _, _ := s.termOrigin(rec); origin == target {
				return rec, true
			}
		case rec.Kind == KindColRef && target.Kind == KindCollection:
			if origin, _, _ := s.origin(rec, KindCollection, KindColRef); origin == target {
				return rec, true
			}
		}
	}
	return nil, false
}

func useKind(f Field) UseKind {
	switch {
	case f.Type == "enum":
		return UseEnum
	case f.Ext:
		return UsePointer
	case f.Name == "parents":
		return UseParent
	case f.Name == "members":
		return UseMember
	}
	return UseReference
}

// recName shows an entry as `handle#id`, or `scope#id` for one without a handle.
func recName(rec *Record) string {
	shown := cmp.Or(Handle(rec.Scope, rec.Kind, rec.Name), rec.Scope)
	return shown + "#" + rec.ID
}

func refWords(ref *Record) string {
	if ref.Kind == KindColRef {
		return "collection reference " + recName(ref)
	}
	return "term reference " + recName(ref)
}

// enumOriginUses are the enumeration fields of the schema extension of reg that name the target
// as their origin: they draw their values from its descendants.
func (s *Set) enumOriginUses(reg *Register, target Hit) []Use {
	if reg.Schema == nil {
		return nil
	}
	var out []Use
	seen := map[string]bool{}
	for _, kind := range []Kind{KindTerm, KindCollection} {
		for _, f := range reg.Schema.Kinds[kind] {
			m := pointer.FindStringSubmatch(f.EnumFrom)
			if !f.Ext || f.Type != "enum" || seen[f.Name] || m == nil {
				continue
			}
			seen[f.Name] = true
			if treg := s.register(m[1]); treg != nil {
				if _, ok := s.reaches(treg, m[2], target.Record); ok {
					out = append(out, Use{Register: reg.Scope, Field: f.Name, Entry: reg.Schema.ExtFile, Kind: UseEnumOrigin})
				}
			}
		}
	}
	return out
}

// inheritedUses are the collections of every register that show a term without holding it as
// member (direct lists the ones that have a member use already), each with its route.
func (s *Set) inheritedUses(target Hit, direct map[string]bool) []Use {
	if target.Record.Kind != KindTerm {
		return nil
	}
	var out []Use
	for _, reg := range s.held() {
		v := s.viewFrom(reg)
		for _, col := range v.CollectionsOf(target) {
			if !direct[reg.Scope+"#"+recName(col)] {
				out = append(out, Use{Register: reg.Scope, Field: "members", Entry: recName(col), Kind: UseInherited, Route: v.membershipRoute(col, target)})
			}
		}
	}
	return out
}

// shows reports whether a resolution shows the target term.
func (s *Set) shows(res Resolution, target Hit) bool {
	shown, _ := s.shownTerms(res)
	return slices.ContainsFunc(shown, func(t shownTerm) bool { return t.reg == target.Register && t.rec == target.Record })
}

// membershipRoute says how the own collection or collection reference col comes to show the term
// (D26, D56, D70): the first member that brings it, or for a collection reference the origin.
func (s *Set) membershipRoute(col *Record, target Hit) string {
	if col.Kind == KindColRef {
		return s.colRefRoute(col, target)
	}
	for _, id := range col.Members {
		if !s.shows(s.Resolve(&Record{Members: []string{id}}), target) {
			continue
		}
		for _, m := range s.Own.ByID(id) {
			switch m.Kind {
			case KindTerm:
				return "descendant of " + recName(m)
			case KindTermRef:
				name := m.Target
				if origin, _, _ := s.termOrigin(m); origin != nil {
					name = recName(origin)
				}
				return fmt.Sprintf("through term reference %s to %s (reach %s)", recName(m), name, cmp.Or(m.Reach, ReachTerm))
			case KindCollection:
				return "through collection " + recName(m)
			case KindColRef:
				return "through collection reference " + recName(m) + ": " + s.colRefRoute(m, target)
			}
		}
	}
	return "through a nested collection"
}

// colRefRoute says how a collection reference shows the term: as a member of the origin
// collection, or as an own child of a term the origin collection reaches (D70).
func (s *Set) colRefRoute(ref *Record, target Hit) string {
	res := s.Resolve(ref)
	origin, oreg, _ := s.origin(ref, KindCollection, KindColRef)
	name := ref.Target
	if origin != nil {
		name = oreg.HandleOf(origin)
	}
	reached := map[shownKey]bool{}
	for _, t := range res.foreign {
		if t.reg == target.Register && t.rec == target.Record {
			return "member of the origin collection " + name
		}
		reached[shownKey{t.reg.Scope, t.rec.ID}] = true
	}
	if parent, direct := s.reachedAncestor(target.Record, reached); parent != "" {
		if direct {
			return "own child of " + parent + ", reached by the origin collection " + name
		}
		return "own descendant of " + parent + ", reached by the origin collection " + name
	}
	return "own child of a term the origin collection " + name + " reaches"
}

// reachedAncestor finds the nearest ancestor of an own term (by the parents of the own register,
// through term references) that is in reached; direct is true when it is a parent. "" when none.
func (s *Set) reachedAncestor(e *Record, reached map[shownKey]bool) (label string, direct bool) {
	seen := map[*Record]bool{e: true}
	for level, depth := []*Record{e}, 0; len(level) > 0; depth++ {
		var next []*Record
		for _, r := range level {
			for _, id := range r.Parents {
				for _, p := range s.Own.ByID(id) {
					term, treg := p, s.Own
					if p.Kind == KindTermRef {
						term, treg, _ = s.termOrigin(p)
					}
					if term == nil || seen[term] {
						continue
					}
					seen[term] = true
					if reached[shownKey{treg.Scope, term.ID}] {
						return recName(term), depth == 0
					}
					if treg == s.Own && term.Kind == KindTerm {
						next = append(next, term)
					}
				}
			}
		}
		level = next
	}
	return "", false
}

// blockUses are the blocks of the documents of the root that show the target, found as `update`
// finds them: the marker names a collection of the own register, resolved as render shows it.
// notes name the blocks that could not be judged because a register they need is missing.
func (s *Set) blockUses(root string, target Hit) (uses []Use, notes []string, err error) {
	if !s.Own.Declared {
		return nil, nil, nil
	}
	docs, err := marked(root)
	if err != nil {
		return nil, nil, err
	}
	for _, doc := range docs {
		blocks, _ := ScanBlocks(doc.text)
		for _, b := range blocks {
			col, problem := s.Own.markerCollection(b.Handle)
			if problem != "" { // a broken marker is a finding of `validate docs`, not a use
				continue
			}
			shown, missing := s.blockShows(col, target)
			where := fmt.Sprintf("%s:%d", doc.rel, b.Line)
			switch {
			case shown:
				uses = append(uses, Use{Register: s.Own.Scope, Field: "block", Entry: where, Kind: UseBlock, Route: "shown by collection " + recName(col)})
			case len(missing) > 0:
				notes = append(notes, fmt.Sprintf("document %s: block %s needs %s, not available on this host", where, b.Handle, registers(missing)))
			}
		}
	}
	return uses, notes, nil
}

// blockShows reports whether the block collection shows the target, and the scopes it needs that
// the set lacks. A term is shown by what the collection resolves to; a collection by being the
// block's collection or the origin of the block's collection reference.
func (s *Set) blockShows(col *Record, target Hit) (shown bool, missing []string) {
	if target.Record.Kind == KindTerm {
		terms, missing := s.shownTerms(s.Resolve(col))
		return slices.ContainsFunc(terms, func(t shownTerm) bool { return t.reg == target.Register && t.rec == target.Record }), missing
	}
	if col == target.Record {
		return true, nil
	}
	if col.Kind != KindColRef {
		return false, nil
	}
	origin, _, gone := s.origin(col, KindCollection, KindColRef)
	if gone != "" {
		missing = []string{gone}
	}
	return origin == target.Record, missing
}

// notChecked lists what Impact did not look at, in the order of the registers the host skipped,
// the registers a held one points at that the set lacks, blocks that need a missing register, and
// the documents of other roots (D51, D103).
func (s *Set) notChecked(blockNotes []string) []string {
	var out []string
	for _, n := range s.Notes {
		out = append(out, strings.TrimPrefix(n, "skip "))
	}
	var missing []string
	for _, reg := range s.held() {
		_, unavailable := s.viewFrom(reg).StaleHandles()
		for _, scope := range unavailable {
			if !slices.Contains(missing, scope) {
				missing = append(missing, scope)
			}
		}
	}
	slices.Sort(missing)
	for _, n := range s.SkipNotes(missing) {
		out = append(out, strings.TrimPrefix(n, "skip "))
	}
	out = append(out, blockNotes...)
	if !s.Own.Declared {
		out = append(out, "documents of this root: no register declared, so no block is resolved")
	}
	return append(out, "documents of other roots: only the documents of this root are scanned")
}
