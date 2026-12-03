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
// route: through which reference, member or collection (Via names the reference).
type Use struct {
	Register string
	Field    string
	Entry    string
	Kind     UseKind
	Route    string
	// Via is the term or collection reference (`scope#id`) that the Route names; "" when the route
	// names none. A use that a reference only makes visible (an enumeration value) may carry another
	// reference or none: the uses a reference needs are what Impact of that reference lists.
	Via string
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
		uses[i] = pyjson.O("register", u.Register, "field", u.Field, "entry", u.Entry, "kind", string(u.Kind), "route", u.Route, "via", u.Via)
	}
	t := r.Target
	return pyjson.O("target", pyjson.O("handle", t.Handle, "id", t.Record.ID, "scope", t.Scope, "kind", string(t.Record.Kind)),
		"uses", uses, "not_checked", slices.Clone(r.NotChecked))
}

// Impact answers "who uses this?" for a query: OpenHost, resolve the one entry the query names, and
// (*Set).Impact. A caller that asks about several entries (import) opens the host once and calls
// (*Set).Impact itself. An ID or name that several entries hold is an invalid-input error that
// lists every hit, in its text and as `hits` of the error result; none is a not-found error.
func Impact(root, query string) (*ImpactReport, error) {
	set, err := OpenHost(root)
	if err != nil {
		return nil, err
	}
	target, notes, err := set.ImpactTarget(query)
	if err != nil {
		return nil, err
	}
	rep, err := set.Impact(root, target)
	if err != nil {
		return nil, err
	}
	rep.Notes = append(rep.Notes, notes...)
	return rep, nil
}

// OpenHost reads what impact looks at (R6, D51): OpenAll's set (the own register and the registers
// the root includes; at a KC root the published copies) plus every register the user config maps
// that the root does not include. One the host cannot read is skipped with a note. The D64 and D66
// checks of the write verbs still read the OpenAll set (open decision). The Set must not change
// between calls of Impact: open or build a new Set for a changed state.
func OpenHost(root string) (*Set, error) {
	set, err := OpenAll(root)
	if err != nil {
		return nil, err
	}
	if err := set.addMapped(); err != nil {
		return nil, err
	}
	return set, nil
}

// addMapped reads the registers the user config maps that the set does not hold yet.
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
			slices.ContainsFunc(s.skips, func(k Skip) bool { return k.Scope == scope }) {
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

// without is the set with one record of the own register left out: what the host would show if the
// reference were removed.
func (s *Set) without(rec *Record) *Set {
	own := *s.Own
	own.Records = slices.Clone(s.Own.Records)
	for i := range s.Own.Records {
		if &s.Own.Records[i] == rec {
			own.Records = slices.Delete(own.Records, i, i+1)
			break
		}
	}
	return &Set{Own: &own, Others: s.Others, Notes: s.Notes, Published: s.Published}
}

// ImpactTarget is the one entry a query names over the registers of the host (any available entry,
// referenced or not): the Hit that Impact takes. Notes are the warnings of the lookup (a discouraged
// name). An ID or name that several entries hold is an invalid-input error that lists every hit, in
// its text and as `hits` of the error result; none is a not-found error. Use it on the set OpenHost
// returned, also when a caller holds a Hit of another set (an OpenAll one): that one is not valid here.
func (s *Set) ImpactTarget(query string) (Hit, []string, error) {
	res := s.Lookup(query, true)
	hits := s.mergeReferencePairs(res.Hits, false)
	switch {
	case len(hits) == 0 && len(res.Removed) > 0:
		return Hit{}, nil, okferr.Newf(okferr.NotFound, "%q is a removed entry", query)
	case len(hits) == 0:
		return Hit{}, nil, okferr.Newf(okferr.NotFound, "no entry %q in the registers of this host", query)
	case len(hits) > 1:
		listed := make([]pyjson.Obj, len(hits))
		for i, h := range hits {
			listed[i] = pyjson.O("handle", h.Handle, "id", h.Record.ID, "scope", h.Scope, "kind", string(h.Record.Kind))
		}
		return Hit{}, nil, okferr.WithResult(okferr.InvalidInput,
			fmt.Sprintf("%q is ambiguous: %s", query, strings.Join(hitNames(hits), ", ")), pyjson.O("hits", listed))
	}
	return hits[0], res.Notes, nil
}

// viewOf is the host as register r sees it (viewFrom), built once per Set: its parent indexes and
// subtrees serve every Impact call on the set. The set is the host's own for r = s.Own.
func (s *Set) viewOf(r *Register) *Set {
	if r == s.Own {
		return s
	}
	if v := s.views[r]; v != nil {
		return v
	}
	if s.views == nil {
		s.views = map[*Register]*Set{}
	}
	v := s.viewFrom(r)
	s.views[r] = v
	return v
}

// impactor is one Impact run: the set, the entry, and what is found on the way.
type impactor struct {
	set    *Set
	root   string
	target Hit
	needs  []string // scopes of registers a field needs that the host lacks
}

func (im *impactor) view(r *Register) *Set { return im.set.viewOf(r) }

// Impact lists the uses of target, an entry the set holds (a hit of its Lookup), and what was not
// checked (R6, D51, D67, D70, D82, D83). The uses are looked for in every register of the set, each
// read as it stands:
//   - pointers: parents, collection members, the target of a reference, extension pointer fields
//     and the values of enumeration fields, also where they run through a reference;
//   - enumeration fields of a schema extension that name the entry as their origin;
//   - collections that show a term without holding it as member (inherited membership, D26), with
//     the route: a descendant of a member, a nested collection, a term reference, or for a collection
//     reference a member of the origin collection or an own child of a term it reaches;
//   - document blocks of the root that show the entry.
//
// The target of a term reference of the own register (a reference is asked about from its own
// root) also gets the uses of its origin that exist only through it: the
// collections, blocks and enumeration values that would be gone if the reference were removed,
// each with Via naming the reference. A register that merely reaches a term through a `subtree`
// reference is no use: only what that register does with it is (D82). A foreign draft is no member
// where it is invisible (R5). NotChecked names what was not looked at: registers the host does not
// give or whose extension is unreadable or faulty, and documents of other roots. This and Impact
// are what OKFT-fydp and OKFT-q4y5 consume. The Set must not change between calls (it keeps its
// views and indexes): open or build a new Set for a changed state.
func (s *Set) Impact(root string, target Hit) (*ImpactReport, error) {
	if !s.holds(target) {
		return nil, okferr.New(okferr.Internal, "impact: the hit is not an entry of this host set: resolve it with ImpactTarget on the set OpenHost returned")
	}
	im := &impactor{set: s, root: root, target: target}
	rep := &ImpactReport{Target: target, Uses: []Use{}, Notes: slices.Clone(s.Own.Notes)}
	direct := map[string]bool{} // collections with a member use: `register#entry`
	for _, reg := range s.held() {
		for _, u := range im.pointerUses(reg) {
			rep.Uses = append(rep.Uses, u)
			if u.Kind == UseMember {
				direct[u.Register+"#"+u.Entry] = true
			}
		}
	}
	for _, reg := range s.held() {
		rep.Uses = append(rep.Uses, im.enumOriginUses(reg)...)
	}
	var blockNotes []string
	switch target.Record.Kind {
	case KindTermRef:
		through, notes, err := im.viaReference(direct)
		if err != nil {
			return nil, err
		}
		rep.Uses, blockNotes = append(rep.Uses, through...), notes
	default:
		rep.Uses = append(rep.Uses, im.inheritedUses(direct)...)
		blocks, notes, err := im.blockUses(s, func(handle string, col *Record) (bool, []string, string) {
			shown, missing := s.blockShows(col, target)
			via := ""
			switch {
			case col.Kind == KindColRef:
				via = refKey(col)
			case shown && target.Record.Kind == KindTerm:
				_, via = s.membershipRoute(col, target)
			}
			return shown, missing, via
		})
		if err != nil {
			return nil, err
		}
		rep.Uses, blockNotes = append(rep.Uses, blocks...), notes
	}
	rep.NotChecked = im.notChecked(blockNotes)
	return rep, nil
}

// holds reports whether the hit is an entry of one of the registers of this set.
func (s *Set) holds(h Hit) bool {
	return h.Record != nil && slices.Contains(s.held(), h.Register) && slices.Contains(h.Register.ByID(h.Record.ID), h.Record)
}

// pointerUses are the uses of the target by the records of reg: every pointer, enumeration value
// and reference target that names it, directly or through a reference of that register.
func (im *impactor) pointerUses(reg *Register) []Use {
	var out []Use
	for i := range reg.Records {
		rec := &reg.Records[i]
		if rec.Kind == KindRemoved || rec == im.target.Record {
			continue
		}
		reg.eachPointer(rec, func(f Field, v string) {
			treg, id := im.set.pointee(reg, f, v)
			if treg == nil {
				return
			}
			via, ok := im.set.reaches(treg, id, im.target.Record)
			if !ok {
				return
			}
			u := Use{Register: reg.Scope, Field: f.Name, Entry: recName(rec), Kind: useKind(f)}
			if via != nil {
				u.Route, u.Via = "through "+refWords(via), refKey(via)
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

// refKey is the `scope#id` of a reference, the form of Use.Via.
func refKey(rec *Record) string { return rec.Scope + "#" + rec.ID }

func refWords(ref *Record) string {
	if ref.Kind == KindColRef {
		return "collection reference " + recName(ref)
	}
	return "term reference " + recName(ref)
}

// enumOriginUses are the enumeration fields of the schema extension of reg that name the target
// as their origin (core enumSpace: they draw their values from its descendants). An origin whose
// register the host lacks is noted for the not-checked list.
func (im *impactor) enumOriginUses(reg *Register) []Use {
	if reg.Schema == nil || im.target.Record.Kind != KindTerm {
		return nil
	}
	var out []Use
	seen := map[string]bool{}
	for _, kind := range []Kind{KindTerm, KindCollection} {
		for _, f := range reg.Schema.Kinds[kind] {
			key := string(kind) + "." + f.Name
			if !f.Ext || f.Type != "enum" || seen[key] {
				continue
			}
			seen[key] = true
			sp := im.view(reg).enumSpace(f)
			switch {
			case sp.missing != "":
				im.needs = append(im.needs, sp.missing)
			case sp.origin == im.target.Record:
				out = append(out, Use{Register: reg.Scope, Field: f.Name, Entry: reg.Schema.ExtFile, Kind: UseEnumOrigin})
			}
		}
	}
	return out
}

// inheritedUses are the collections of every register that show a term without holding it as
// member (direct lists the ones that have a member use already), each with its route.
func (im *impactor) inheritedUses(direct map[string]bool) []Use {
	if im.target.Record.Kind != KindTerm {
		return nil
	}
	var out []Use
	for _, reg := range im.set.held() {
		v := im.view(reg)
		for _, col := range v.CollectionsOf(im.target) {
			if !direct[reg.Scope+"#"+recName(col)] {
				out = append(out, inheritedUse(v, reg, col, im.target))
			}
		}
	}
	return out
}

// inheritedUse is the use of a term by a collection of register reg (seen through view v) that
// shows it without holding it as member. A collection reference holds `target`, a collection
// `members`.
func inheritedUse(v *Set, reg *Register, col *Record, target Hit) Use {
	route, via := v.membershipRoute(col, target)
	field := "members"
	if col.Kind == KindColRef {
		field = "target"
	}
	return Use{Register: reg.Scope, Field: field, Entry: recName(col), Kind: UseInherited, Route: route, Via: via}
}

// viaReference are the uses of the origin of the target term reference that run through it: what
// the own register shows or holds only because of it, found by taking it out (without).
func (im *impactor) viaReference(direct map[string]bool) (uses []Use, notes []string, err error) {
	s, ref := im.set, im.target.Record
	origin, oreg, _ := s.termOrigin(ref)
	if origin == nil || oreg == s.Own || im.target.Register != s.Own {
		return nil, nil, nil
	}
	term := Hit{Record: origin, Register: oreg, Handle: oreg.HandleOf(origin), Scope: oreg.Scope}
	gone := s.without(ref)
	stillShown := func(col *Record) bool {
		for _, c := range gone.Own.ByID(col.ID) {
			if c.Kind == col.Kind && gone.shows(gone.Resolve(c), term) {
				return true
			}
		}
		return false
	}
	for _, col := range s.CollectionsOf(term) {
		if !direct[s.Own.Scope+"#"+recName(col)] && !stillShown(col) {
			u := inheritedUse(s, s.Own, col, term)
			u.Via = refKey(ref)
			uses = append(uses, u)
		}
	}
	blocks, notes, err := im.blockUses(s, func(handle string, col *Record) (bool, []string, string) {
		shown, missing := s.blockShows(col, term)
		if shown {
			if other, problem := gone.Own.markerCollection(handle); problem == nil {
				shown, _ = gone.blockShows(other, term)
				shown = !shown
			}
		}
		return shown, missing, refKey(ref)
	})
	if err != nil {
		return nil, nil, err
	}
	uses = append(uses, blocks...)
	// an enumeration value of the own register on an entry of the origin's register that is valid
	// with the reference and not without it: the reference makes it visible (D102), also for a
	// child that only reach `subtree` brings
	for _, kind := range []Kind{KindTerm, KindCollection} {
		for _, f := range s.Own.schema().Kinds[kind] {
			if !f.Ext || f.Type != "enum" {
				continue
			}
			with, without := s.enumSpace(f), gone.enumSpace(f)
			if with.origin == nil {
				continue
			}
			for i := range s.Own.Records {
				rec := &s.Own.Records[i]
				v, ok := rec.Extra[f.Name].(string)
				if m := pointer.FindStringSubmatch(v); rec.Kind != kind || !ok || m == nil || m[1] != oreg.Scope {
					continue
				}
				if s.enumProblem(f, with, v) == "" && gone.enumProblem(f, without, v) != "" {
					uses = append(uses, Use{Register: s.Own.Scope, Field: f.Name, Entry: recName(rec), Kind: UseEnum,
						Route: "visible only through " + refWords(ref), Via: refKey(ref)})
				}
			}
		}
	}
	return uses, notes, nil
}

// membershipRoute says how the own collection or collection reference col comes to show the term
// (D26, D56, D70): the first member that brings it, or for a collection reference the origin. via
// is the reference (`scope#id`) the route runs through, "" when it runs through none.
func (s *Set) membershipRoute(col *Record, target Hit) (route, via string) {
	if route, via, found := s.routeOf(col, target, map[*Record]bool{}); found {
		return route, via
	}
	return "through a nested collection", ""
}

// routeOf is membershipRoute; seen ends a nesting of collections that was written as a cycle, and
// found is false when no member of col shows the term outside of it. A nested collection takes the
// reference of the route inside it.
func (s *Set) routeOf(col *Record, target Hit, seen map[*Record]bool) (route, via string, found bool) {
	seen[col] = true
	if col.Kind == KindColRef {
		return s.colRefRoute(col, target), refKey(col), true
	}
	for _, id := range col.Members {
		if !s.shows(s.Resolve(&Record{Members: []string{id}}), target) {
			continue
		}
		for _, m := range s.Own.ByID(id) {
			switch m.Kind {
			case KindTerm:
				return "descendant of " + recName(m), "", true
			case KindTermRef:
				name := m.Target
				if origin, _, _ := s.termOrigin(m); origin != nil {
					name = recName(origin)
				}
				return fmt.Sprintf("through term reference %s to %s (reach %s)", recName(m), name, cmp.Or(m.Reach, ReachTerm)), refKey(m), true
			case KindCollection:
				if seen[m] {
					continue
				}
				if _, inner, ok := s.routeOf(m, target, seen); ok {
					return "through collection " + recName(m), inner, true
				}
			case KindColRef:
				return "through collection reference " + recName(m) + ": " + s.colRefRoute(m, target), refKey(m), true
			}
		}
	}
	return "", "", false
}

// shows reports whether a resolution shows the target term.
func (s *Set) shows(res Resolution, target Hit) bool {
	shown, _ := s.shownTerms(res)
	return slices.ContainsFunc(shown, func(t shownTerm) bool { return t.reg == target.Register && t.rec == target.Record })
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

// blockUses are the blocks of the documents of the root that show the entry, found as `update`
// finds them: the marker names a collection of the own register, resolved as render shows it.
// test says for each block (marker handle and collection) whether it counts, which registers it
// needs that the set lacks, and the reference the block runs through. notes name the blocks that
// could not be judged because a register they need is missing.
func (im *impactor) blockUses(s *Set, test func(handle string, col *Record) (bool, []string, string)) (uses []Use, notes []string, err error) {
	if !s.Own.Declared {
		return nil, nil, nil
	}
	docs, err := marked(im.root)
	if err != nil {
		return nil, nil, err
	}
	for _, doc := range docs {
		blocks, _ := ScanBlocks(doc.text)
		for _, b := range blocks {
			col, problem := s.Own.markerCollection(b.Handle)
			if problem != nil { // a broken marker is a finding of `validate docs`, not a use
				continue
			}
			shown, missing, via := test(b.Handle, col)
			where := fmt.Sprintf("%s:%d", doc.rel, b.Line)
			switch {
			case shown:
				uses = append(uses, Use{Register: s.Own.Scope, Field: "block", Entry: where, Kind: UseBlock, Route: "shown by collection " + recName(col), Via: via})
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

// notChecked lists what Impact did not look at: the registers the host skipped or read without
// their extension, the registers a held one points at or an enumeration needs that the host lacks,
// extensions that are faulty, blocks that need a missing register, and what is never looked at:
// registers the host does not map, and the documents of other roots (D51, D103).
func (im *impactor) notChecked(blockNotes []string) []string {
	s := im.set
	var out []string
	say := func(k Skip) { out = append(out, "register '"+k.Scope+"': "+k.Reason) }
	for _, k := range s.skips {
		say(k)
	}
	missing := append(slices.Clone(im.needs), s.pointerGaps()...)
	slices.Sort(missing)
	for _, k := range s.unreached(slices.Compact(missing)) {
		say(k)
	}
	for _, reg := range s.held() {
		if reg.Schema != nil && len(reg.Schema.Findings) > 0 {
			out = append(out, fmt.Sprintf("extension %s of register '%s': faulty, its fields were not checked", reg.Schema.ExtFile, reg.Scope))
		}
	}
	out = append(out, blockNotes...)
	if !s.Own.Declared {
		out = append(out, "documents of this root: no register declared, so no block is resolved")
	}
	if s.Published {
		out = append(out, "registers not published to this KC root: not known, not checked")
	} else {
		out = append(out, "registers this host does not map in okf.config.toml: not known, not checked")
	}
	return append(out, "documents of other roots: only the documents of this root are scanned")
}

// pointerGaps are the scopes (sorted) that the pointers of some held register name and the host
// lacks (StaleHandles), computed once per set.
func (s *Set) pointerGaps() []string {
	if !s.gapsDone {
		for _, reg := range s.held() {
			_, unavailable := s.viewOf(reg).StaleHandles()
			s.gaps = append(s.gaps, unavailable...)
		}
		slices.Sort(s.gaps)
		s.gaps, s.gapsDone = slices.Compact(s.gaps), true
	}
	return s.gaps
}
