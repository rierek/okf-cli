package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// The presentation forms of a collection (R16).
const (
	FormList  = "list"
	FormTable = "table"
)

// NewCollection is the request of `add --collection`: Members are any queries that find one term,
// term reference, collection or collection reference of the register; Form is empty for list.
type NewCollection struct {
	Name        string
	Summary     string
	Description string
	Form        string
	NamesLang   string
	Members     []string
}

// Resolution is a collection with its nested collections resolved (R18): the presentation of the
// outermost collection and every term or term reference it reaches once, in ID order. The
// collection references it reaches wait in colrefs; Set.Resolve fills foreign (the terms of
// other registers they show) and missing (the registers they need and the host lacks).
type Resolution struct {
	Form      string
	NamesLang string
	Terms     []*Record

	colrefs []*Record
	foreign []shownTerm
	missing []string
}

// resolve resolves a collection of the register. A member term brings all its descendants (D26);
// a nested collection brings its members the same way; a term reached twice appears once, by ID;
// the presentation of a nested collection plays no part (D5). A member that points at no entry,
// and a collection reference (another register), bring nothing here: they come back in colrefs
// for Set.Resolve. A term reference brings its own
// children only; more(ref) lists the children it brings besides (the referenced children of the
// origin, see Set.Resolve), nil when there are none.
func (r *Register) resolve(col *Record, more func(ref *Record) []*Record) Resolution {
	terms, colrefs := r.reach(col, more)
	res := Resolution{Form: col.Form, NamesLang: col.NamesLang, Terms: make([]*Record, 0, len(terms)), colrefs: colrefs}
	if res.Form == "" {
		res.Form = FormList
	}
	for _, rec := range terms {
		res.Terms = append(res.Terms, rec)
	}
	slices.SortFunc(res.Terms, func(a, b *Record) int { return strings.Compare(a.ID, b.ID) })
	return res
}

// reach walks the members of col: the terms it holds with their descendants, by ID, and the
// collection references it holds. Each collection is walked once, so a cycle that
// was written by hand ends the walk.
func (r *Register) reach(col *Record, more func(ref *Record) []*Record) (terms map[string]*Record, colrefs []*Record) {
	collections, terms := map[string]bool{}, map[string]*Record{}
	children := map[string][]*Record{}
	for i := range r.Records {
		if rec := &r.Records[i]; rec.Kind == KindTerm {
			for _, parent := range rec.Parents {
				children[parent] = append(children[parent], rec)
			}
		}
	}
	var take func(rec *Record)
	take = func(rec *Record) {
		if _, seen := terms[rec.ID]; !seen {
			terms[rec.ID] = rec
			for _, child := range children[rec.ID] {
				take(child)
			}
			if more != nil && rec.Kind == KindTermRef {
				for _, child := range more(rec) {
					take(child)
				}
			}
		}
	}
	var walk func(c *Record)
	walk = func(c *Record) {
		if collections[c.ID] {
			return
		}
		collections[c.ID] = true
		if c.Kind == KindColRef {
			colrefs = append(colrefs, c)
			return
		}
		for _, id := range c.Members {
			for _, m := range r.ByID(id) {
				switch m.Kind {
				case KindCollection, KindColRef:
					walk(m)
				case KindTerm, KindTermRef:
					take(m)
				}
			}
		}
	}
	walk(col)
	return terms, colrefs
}

// CollectionsOf lists the own collections and collection references that hold the entry of a hit,
// in ID order. Only terms have collections. Nothing is stored at the term: the answer is computed
// from the members (D19) and counted as render shows them (Resolve, shownTerms), so a collection
// holds a term that is a member, a descendant of a member, reached by a nested collection, brought
// by a term reference, or shown by a collection reference. An entry of another register counts by
// origin, whichever reference reaches it.
func (s *Set) CollectionsOf(h Hit) []*Record {
	if h.Record.Kind != KindTerm {
		return nil
	}
	var out []*Record
	for i := range s.Own.Records {
		col := &s.Own.Records[i]
		if col.Kind != KindCollection && col.Kind != KindColRef {
			continue
		}
		shown, _ := s.shownTerms(s.Resolve(col))
		if slices.ContainsFunc(shown, func(t shownTerm) bool { return t.reg == h.Register && t.rec == h.Record }) {
			out = append(out, col)
		}
	}
	return out
}

// refuseCollectionSlug refuses a collection name whose slug another collection or collection
// reference holds, as the handle would repeat. selfID is the entry that is renamed, none for a new one.
func (p *Plan) refuseCollectionSlug(name, selfID string) {
	if Slug(name) == "" {
		return
	}
	for i := range p.reg.Records {
		other := &p.reg.Records[i]
		if (other.Kind == KindCollection || other.Kind == KindColRef) && other.ID != selfID && Slug(other.Name) == Slug(name) {
			term := p.reg.HandleOf(other) + "#" + other.ID
			p.refuse(fmt.Sprintf("name %q is taken: collection %q of %s", name, other.Name, term), term)
		}
	}
}

// PlanAddCollection plans a new collection (R16): a generated ID, the handle `<scope>.col.<slug>`,
// form list unless asked. The plan lists every refusal at once: a missing field, a name that
// another collection already holds (by slug, as its handle would repeat), a form that is none of
// list and table, a member that is none or many. A member may be the foreign handle of a term the
// register references directly, as for assign.
func (s *Set) PlanAddCollection(in NewCollection, check DependentCheck) *Plan {
	r := s.Own
	p := r.newPlan("add")
	p.set = s
	if len(p.Refusals) > 0 {
		return p
	}
	rec := Record{Kind: KindCollection, Name: p.normName(in.Name), Summary: p.normSummary(in.Summary),
		Description: normDescription(in.Description), Form: in.Form, NamesLang: in.NamesLang, Members: []string{}}
	switch rec.Form {
	case "":
		rec.Form = FormList
	case FormList, FormTable:
	default:
		p.refuse(fmt.Sprintf("form %q: list or table", rec.Form), "")
	}
	for _, q := range in.Members {
		if m := s.pickEntry(p, "member", q, memberKinds); m != nil && !slices.Contains(rec.Members, m.ID) {
			rec.Members = append(rec.Members, m.ID)
		}
	}
	p.refuseCollectionSlug(rec.Name, "")
	id, ok := p.freeID()
	if !ok {
		p.refuse("the register has no free ID left", "")
	}
	if len(p.Refusals) == 0 {
		rec.ID = id
		rec.Handle = r.HandleOf(&rec)
		p.Changes = append(p.Changes, Change{Op: OpAdd, ID: id, Entry: &rec})
	}
	p.check(check)
	return p
}

// memberKinds are the records a collection can hold (members of the core schema).
var memberKinds = []Kind{KindTerm, KindTermRef, KindCollection, KindColRef}

// pick finds the one record of the register that q names and that has one of the kinds. A name
// that only an entry of another kind, or a removed entry, answers to is reported as that.
func (r *Register) pick(role, q string, of []Kind) (*Record, string) {
	res := r.Lookup(q)
	var hits []Hit
	for _, h := range res.Hits {
		if slices.Contains(of, h.Record.Kind) {
			hits = append(hits, h)
		}
	}
	switch len(hits) {
	case 0:
		switch {
		case len(res.Hits) > 0:
			return nil, fmt.Sprintf("%s %q is a %s, not a %s", role, q, kindWords([]Kind{res.Hits[0].Record.Kind}), kindWords(of))
		case len(res.Removed) > 0:
			return nil, fmt.Sprintf("%s %q is a removed entry", role, q)
		}
		hint := ""
		if slices.Contains(of, KindTermRef) {
			hint = " (a foreign term is reached through its term reference)"
		}
		return nil, fmt.Sprintf("%s %q: no %s in this register%s", role, q, kindWords(of), hint)
	case 1:
		return hits[0].Record, ""
	}
	var shown []string
	for _, h := range hits {
		shown = append(shown, h.Handle+"#"+h.Record.ID)
	}
	return nil, fmt.Sprintf("%s %q is ambiguous: %s", role, q, strings.Join(shown, ", "))
}

func kindWords(kinds []Kind) string {
	label := map[Kind]string{KindTerm: "term", KindTermRef: "term reference", KindCollection: "collection", KindColRef: "collection reference"}
	words := make([]string, len(kinds))
	for i, k := range kinds {
		words[i] = label[k]
	}
	if n := len(words); n > 1 {
		return strings.Join(words[:n-1], ", ") + " or " + words[n-1]
	}
	return words[0]
}

// PlanAssign plans `assign` (R17): the term or collection becomes a member of the collection. The
// plan's Terms are the terms that come along, the member and all its descendants (below a term
// reference, the referenced children of the origin, D58), as far as the collection did not hold
// them before.
func (s *Set) PlanAssign(collection, member string, check DependentCheck) *Plan {
	return s.planMembership("assign", collection, member, check)
}

// PlanUnassign plans `unassign`: the entry stops being a member of the collection. The plan's
// Terms are the terms that leave the collection; one that another member still brings stays.
func (s *Set) PlanUnassign(collection, member string, check DependentCheck) *Plan {
	return s.planMembership("unassign", collection, member, check)
}

// refKinds maps the kind of a foreign entry to the own reference that stands for it.
var refKinds = map[Kind]Kind{KindTerm: KindTermRef, KindCollection: KindColRef}

// pickEntry is the one resolver of the own entry that a write verb's query names (R1, R40, R44):
// parent, member or collection, for `add --parent`, `add --collection --member`, `assign` and
// `unassign`. A query of any form that finds several entries of the kinds, own or foreign, refuses
// the plan and lists every hit (ambiguousHits; a reference and its target are one hit). One hit
// that is an own entry is used itself; a foreign term or collection stands for the own reference
// that points straight at it, and is refused with the way to reference it when there is none. No
// hit gives the text of Register.pick, with the way to reference when the available registers hold
// the entry: one hit says how, several are listed. nil when the plan is refused.
func (s *Set) pickEntry(p *Plan, role, q string, of []Kind) *Record {
	hits, ambiguous := s.ambiguousHits(p, role, q, of...)
	if ambiguous {
		return nil
	}
	if len(hits) == 1 && hits[0].Register == s.Own {
		return hits[0].Record
	}
	if len(hits) == 0 && len(s.Own.Lookup(q).Hits) == 0 {
		hits = s.availableForeign(q, of) // never counts toward ambiguity: it only words the refusal
	}
	switch {
	case len(hits) > 1:
		p.refuse(fmt.Sprintf("%s %q names several entries of other registers, reference one first: %s",
			role, q, strings.Join(hitNames(hits), ", ")), "")
	case len(hits) == 1 && hits[0].Register != s.Own && slices.Contains(of, refKinds[hits[0].Record.Kind]):
		if direct := s.directReference(hits[0].Record); direct != nil {
			return direct
		}
		p.refuse(s.referenceFirst(role, q, hits[0]), "")
	default:
		_, problem := s.Own.pick(role, q, of)
		p.refuse(problem, "")
	}
	return nil
}

// availableForeign are the entries of other registers that a query finds over every available
// register (the unreferenced ones too) and that the own register could reference as one of the kinds.
func (s *Set) availableForeign(q string, of []Kind) []Hit {
	var out []Hit
	for _, h := range s.Lookup(q, true).Hits {
		if h.Origin != OriginOwn && slices.Contains(of, refKinds[h.Record.Kind]) {
			out = append(out, h)
		}
	}
	return out
}

// referenceFirst words the refusal of a foreign entry that the own register does not reference
// directly: it reaches it only through a subtree or a reference chain, or not at all.
func (s *Set) referenceFirst(role, q string, h Hit) string {
	how := "does not reference it"
	if via, branch := s.referenceTo(h.Record); via != nil {
		if branch {
			how = fmt.Sprintf("reaches it only through the subtree of reference %s", via.ID)
		} else {
			how = fmt.Sprintf("reaches it only through the reference chain of %s", via.ID)
		}
	}
	return fmt.Sprintf("%s %q is the %s %s#%s of register %s and the own register %s: reference it first (okf glossary reference %s)",
		role, q, kindWords([]Kind{h.Record.Kind}), h.Handle, h.Record.ID, h.Scope, how, h.Handle)
}

func (s *Set) planMembership(verb, collection, member string, check DependentCheck) *Plan {
	r := s.Own
	p := r.newPlan(verb)
	p.Terms = []string{} // an assign or unassign plan always has the list, empty or not
	if len(p.Refusals) > 0 {
		return p
	}
	col := s.pickEntry(p, "collection", collection, []Kind{KindCollection})
	m := s.pickEntry(p, "member", member, memberKinds)
	if col == nil || m == nil {
		return p
	}
	held := slices.Contains(col.Members, m.ID)
	switch {
	case verb == "assign" && held:
		p.refuse(fmt.Sprintf("%s is already a member of %s", r.Pointers([]string{m.ID})[0], r.HandleOf(col)), "")
	case verb == "unassign" && !held:
		p.refuse(fmt.Sprintf("%s is no direct member of %s", r.Pointers([]string{m.ID})[0], r.HandleOf(col)), "")
	case verb == "assign" && (m.Kind == KindCollection || m.Kind == KindColRef):
		if s.reachedCollections(r, m)[shownKey{r.Scope, col.ID}] {
			p.refuse(fmt.Sprintf("%s would hold %s, which holds it: a cycle of collections", r.HandleOf(col), r.HandleOf(m)), "")
		}
	}
	if len(p.Refusals) > 0 {
		return p
	}
	changed := *col
	if verb == "assign" {
		changed.Members = append(slices.Clone(col.Members), m.ID)
	} else {
		changed.Members = slices.DeleteFunc(slices.Clone(col.Members), func(id string) bool { return id == m.ID })
	}
	p.Changes = append(p.Changes, Change{Op: OpReplace, ID: col.ID, Entry: &changed, at: col.Line})
	// the terms are counted as a block shows them: a term reached by two references counts once,
	// by origin, and a foreign draft or a register the host does not give counts not at all
	before, _ := s.shownTerms(s.Resolve(col))
	after, _ := s.shownTerms(s.Resolve(&changed))
	if verb == "unassign" {
		before, after = after, before
	}
	was := map[shownKey]bool{}
	for _, t := range before {
		was[shownKey{t.reg.Scope, t.rec.ID}] = true
	}
	for _, t := range after {
		if was[shownKey{t.reg.Scope, t.rec.ID}] {
			continue
		}
		if t.reg == r {
			shown, _ := r.Pointer(t.rec.ID)
			p.Terms = append(p.Terms, shown)
		} else {
			p.Terms = append(p.Terms, t.reg.HandleOf(t.rec)+"#"+t.rec.ID)
		}
	}
	p.check(check)
	return p
}
