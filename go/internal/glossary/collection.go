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

// collectionsOf lists the collections of the register that hold the record, in ID order. Nothing
// is stored at the term: the answer is computed from the members of the collections (D19), so a
// collection holds a term that is a member, a descendant of a member, or reached by a nested
// collection; more adds the children a term reference brings (see resolve).
func (r *Register) collectionsOf(id string, more func(ref *Record) []*Record) []*Record {
	var out []*Record
	for i := range r.Records {
		if col := &r.Records[i]; col.Kind == KindCollection {
			if _, held := r.resolve(col, more).has(id); held {
				out = append(out, col)
			}
		}
	}
	return out
}

func (res Resolution) has(id string) (*Record, bool) {
	for _, rec := range res.Terms {
		if rec.ID == id {
			return rec, true
		}
	}
	return nil, false
}

// CollectionsOf lists the own collections that hold the entry of a hit. An entry of another
// register is held through every term reference that the own register keeps to it, a direct one or
// one through a chain. Only terms have collections.
func (s *Set) CollectionsOf(h Hit) []*Record {
	if h.Record.Kind != KindTerm {
		return nil
	}
	if h.Register == s.Own {
		return s.Own.collectionsOf(h.Record.ID, s.chainChildren)
	}
	// every own reference to the term counts: two may reach it, one direct and one through a chain
	var out []*Record
	for i := range s.Own.Records {
		ref := &s.Own.Records[i]
		if ref.Kind != KindTermRef {
			continue
		}
		if origin, _, _ := s.termOrigin(ref); origin != h.Record {
			continue
		}
		for _, col := range s.Own.collectionsOf(ref.ID, s.chainChildren) {
			if !slices.Contains(out, col) {
				out = append(out, col)
			}
		}
	}
	slices.SortFunc(out, func(a, b *Record) int { return strings.Compare(a.ID, b.ID) })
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
// list and table, a member that is none or many.
func (r *Register) PlanAddCollection(in NewCollection, check DependentCheck) *Plan {
	p := r.newPlan("add")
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
		if m, problem := r.pick("member", q, memberKinds); problem != "" {
			p.refuse(problem, "")
		} else if !slices.Contains(rec.Members, m.ID) {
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

// pickOwn is pick for the own register, except that a bare ID that an entry of another available
// register answers to as well is ambiguous: every hit is listed (R40). A name or handle names the
// own entry, as a foreign one is reached only through its reference.
func (s *Set) pickOwn(role, q string, of []Kind) (*Record, string) {
	if hits := s.Lookup(q, false).Hits; idPattern.MatchString(q) && len(hits) > 1 && slices.ContainsFunc(hits, func(h Hit) bool { return h.Register != s.Own }) {
		return nil, fmt.Sprintf("%s %q is ambiguous: %s", role, q, strings.Join(hitNames(hits), ", "))
	}
	return s.Own.pick(role, q, of)
}

func (s *Set) planMembership(verb, collection, member string, check DependentCheck) *Plan {
	r := s.Own
	p := r.newPlan(verb)
	p.Terms = []string{} // an assign or unassign plan always has the list, empty or not
	if len(p.Refusals) > 0 {
		return p
	}
	col, problem := s.pickOwn("collection", collection, []Kind{KindCollection})
	if problem != "" {
		p.refuse(problem, "")
	}
	m, problem := s.pickOwn("member", member, memberKinds)
	if problem != "" {
		p.refuse(problem, "")
	}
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
