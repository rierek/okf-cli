package glossary

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// ReachTerm is the reach of a term reference that brings only its own term (D56, D58).
const ReachTerm = "term"

// termOrigin follows a term reference through the registers of the set to the term it finally
// names, the authoritative one even through a chain of references (R3, R43). It returns no term
// when the chain breaks: missing is then the scope of the register the set does not hold, empty
// when the register has no such term or the chain loops.
func (s *Set) termOrigin(ref *Record) (rec *Record, reg *Register, missing string) {
	if r, ok := s.origins[ref]; ok {
		return r.rec, r.reg, r.missing
	}
	rec, reg, missing = s.origin(ref, KindTerm, KindTermRef)
	if s.origins == nil {
		s.origins = map[*Record]termOriginResult{}
	}
	s.origins[ref] = termOriginResult{rec, reg, missing}
	return rec, reg, missing
}

// termOriginResult is what termOrigin answers for one term reference, kept per Set.
type termOriginResult struct {
	rec     *Record
	reg     *Register
	missing string
}

// register is the register of the set with this scope, the own one included (a register may
// point back into the own register); nil when the set does not hold it.
func (s *Set) register(scope string) *Register {
	if scope == s.Own.Scope {
		return s.Own
	}
	if i := slices.IndexFunc(s.Others, func(r *Register) bool { return r.Scope == scope }); i >= 0 {
		return s.Others[i]
	}
	return nil
}

// origin follows a reference of kind via through the registers of the set to the entry of kind
// plain it finally names (D61: a collection reference works like a term reference).
func (s *Set) origin(ref *Record, plain, via Kind) (rec *Record, reg *Register, missing string) {
	seen := map[*Record]bool{}
	for cur := ref; !seen[cur]; {
		seen[cur] = true
		m := pointer.FindStringSubmatch(cur.Target)
		if m == nil {
			return nil, nil, ""
		}
		reg = s.register(m[1])
		if reg == nil {
			return nil, nil, m[1]
		}
		var next *Record
		for _, r := range reg.ByID(m[2]) {
			if r.Kind == plain || r.Kind == via {
				next = r
				break
			}
		}
		switch {
		case next == nil:
			return nil, nil, ""
		case next.Kind == plain:
			return next, reg, ""
		}
		cur = next
	}
	return nil, nil, ""
}

// pointsAt reports whether the entry of register reg with this ID is the term, itself or through
// term references.
func (s *Set) pointsAt(reg *Register, id string, term *Record) bool {
	for _, rec := range reg.ByID(id) {
		switch rec.Kind {
		case KindTerm:
			if rec == term {
				return true
			}
		case KindTermRef:
			if origin, _, _ := s.termOrigin(rec); origin == term {
				return true
			}
		}
	}
	return false
}

// inView reports whether a term shows to the own root: an own term in any status, a term of
// another register unless foreignOrigin keeps it out (never a draft, R5, D62).
func (s *Set) inView(rec *Record) bool {
	if rec.Scope == s.Own.Scope {
		return true
	}
	_, ok := s.foreignOrigin(rec, true)
	return ok
}

// referencedChildren are the term references of register reg whose origin term is a child of the
// term in its own register: child and parent are both referenced (D58). Parent and child must be
// in view (inView): a foreign draft brings nothing (R5, D62).
func (s *Set) referencedChildren(reg *Register, parent *Record) []*Record {
	if parent == nil || !s.inView(parent) {
		return nil
	}
	var out []*Record
	for _, ref := range s.refIndexOf(reg).children[parent] {
		if child, _, _ := s.termOrigin(ref); child != parent && s.inView(child) {
			out = append(out, ref)
		}
	}
	return out
}

// chainChildren is what a term reference of a collection of register reg brings besides its own
// children: the referenced children of reach `term` among the term references of reg, each walked
// on by take, and for reach `subtree` the term references of reg to any term of the subtree, whose
// own children come along (R44).
func (s *Set) chainChildren(reg *Register) func(ref *Record) []*Record {
	return func(ref *Record) []*Record {
		parent, preg, _ := s.termOrigin(ref)
		out := s.referencedChildren(reg, parent)
		if ref.Reach == ReachSubtree && parent != nil {
			for _, d := range s.visibleSubtree(parent, preg) {
				out = append(out, s.refsTo(reg, d)...)
			}
		}
		return out
	}
}

// Resolve resolves a collection of the own register (see resolve), follows the unbroken chains of
// referenced terms below a term reference (R44, D58) and adds what its collection references
// bring (R21, D70). col may be a collection reference itself.
func (s *Set) Resolve(col *Record) Resolution {
	res := s.Own.resolve(col, s.chainChildren(s.Own))
	if len(res.colrefs) > 0 {
		s.addColRefs(col, &res)
	}
	return res
}

// brought are the handles of the terms a reference to the term brings: the term, the referenced
// descendants in an unbroken chain and, for reach `subtree`, every descendant in view; the term
// first.
func (s *Set) brought(term *Record, reg *Register, reach string) []string {
	seen := map[*Record]bool{term: true}
	out := []string{reg.HandleOf(term)}
	for queue := []*Record{term}; len(queue) > 0; queue = queue[1:] {
		for _, ref := range s.referencedChildren(s.Own, queue[0]) {
			if child, creg, _ := s.termOrigin(ref); !seen[child] {
				seen[child] = true
				out = append(out, creg.HandleOf(child))
				queue = append(queue, child)
			}
		}
	}
	if reach == ReachSubtree {
		for _, d := range s.visibleSubtree(term, reg) {
			if !seen[d] {
				seen[d] = true
				out = append(out, reg.HandleOf(d))
			}
		}
	}
	return out
}

// hitNames shows each hit as `handle#id`, or `scope#id` for an entry without a handle.
func hitNames(hits []Hit) []string {
	names := make([]string, len(hits))
	for i, h := range hits {
		names[i] = pointerOf(h)
	}
	return names
}

// PlanReference plans `reference` (R15, R20): the own register gets a term reference to the term
// of another register that the query names: an entry of its own ID, the target `handle#id`, the
// reach and nothing else. The reach is `term` or `subtree` (R44); empty means `term` for a new
// entry and the reach it has for an existing one. The query reaches every available register (an
// ID or handle anywhere, a name in any included one) and must name exactly one entry, a term or
// collection of another register; several hits are listed. A collection gets a collection
// reference named `name` (see planColRef). A target the register already references, compared by
// ID, stays one entry: only a reach that differs changes its line. The plan's Terms are the terms
// the reference brings.
func (s *Set) PlanReference(query, name, reach string, check DependentCheck) *Plan {
	p := s.Own.newPlan("reference")
	if reach != "" && reach != ReachTerm && reach != ReachSubtree {
		p.refuse(fmt.Sprintf("reach %q: %s or %s", reach, ReachTerm, ReachSubtree), "")
	}
	p.Terms = []string{}
	if len(p.Refusals) > 0 {
		return p
	}
	res := s.Lookup(query, true)
	res.Hits = s.mergeReferencePairs(res.Hits, false)
	switch {
	case len(res.Hits) == 0 && len(res.Removed) > 0:
		p.refuse(fmt.Sprintf("term %q is a removed entry", query), "")
	case len(res.Hits) == 0:
		p.refuse(fmt.Sprintf("term %q: no term in the own or the available registers", query), "")
	case len(res.Hits) > 1:
		p.refuse(fmt.Sprintf("term %q is ambiguous: %s", query, strings.Join(hitNames(res.Hits), ", ")), "")
	}
	if len(p.Refusals) > 0 {
		return p
	}
	h := res.Hits[0]
	switch {
	case h.Origin == OriginOwn:
		p.refuse(fmt.Sprintf("%s is an entry of the own register: reference a term of another register", hitNames(res.Hits)[0]), "")
	case h.Record.Kind == KindCollection && reach != "":
		p.refuse(fmt.Sprintf("--reach %q: only a term reference has a reach, %s is a collection", reach, hitNames(res.Hits)[0]), "")
	case h.Record.Kind == KindCollection:
		return s.planColRef(p, h, name, check)
	case h.Record.Kind != KindTerm:
		p.refuse(fmt.Sprintf("%s is a %s, not a term or collection", hitNames(res.Hits)[0], kindWords([]Kind{h.Record.Kind})), "")
	case name != "":
		p.refuse(fmt.Sprintf("--name %q: only a collection reference has a name, %s is a term", name, hitNames(res.Hits)[0]), "")
	}
	if len(p.Refusals) > 0 {
		return p
	}
	existing := s.directReference(h.Record)
	want := cmp.Or(reach, ReachTerm)
	if existing != nil {
		want = cmp.Or(reach, existing.Reach, ReachTerm)
	}
	p.Terms = s.brought(h.Record, h.Register, want)
	if existing != nil {
		if want != cmp.Or(existing.Reach, ReachTerm) {
			changed := *existing
			changed.Reach = want
			p.Changes = append(p.Changes, Change{Op: OpReplace, ID: existing.ID, Entry: &changed, at: existing.Line})
			p.check(check)
		}
		return p
	}
	id, ok := p.freeID()
	if !ok {
		p.refuse("the register has no free ID left", "")
		return p
	}
	rec := Record{ID: id, Kind: KindTermRef, Target: h.Handle + "#" + h.Record.ID, Reach: want}
	p.Changes = append(p.Changes, Change{Op: OpAdd, ID: id, Entry: &rec})
	p.check(check)
	return p
}

// directReference is the term or collection reference of the own register that points straight at
// the record, compared by scope and ID (D60); nil when there is none. A reference through another
// register's reference is another entry.
func (s *Set) directReference(rec *Record) *Record {
	kind := KindTermRef
	if rec.Kind == KindCollection {
		kind = KindColRef
	}
	return s.refIndexOf(s.Own).direct[targetKey{kind, rec.Scope, rec.ID}]
}

// PlanSet plans `set` over the registers of the set: the own register changes only its own terms.
// A query that finds several terms is ambiguous and lists every hit; one that finds a term of
// another register, or an own term reference to one, is refused with the origin register named
// (R43). Everything else is planSetOwn.
func (s *Set) PlanSet(term string, assignments []string, check DependentCheck) *Plan {
	p := s.Own.newPlan("set")
	if len(p.Refusals) > 0 {
		return p
	}
	terms, ambiguous := s.ambiguousHits(p, "term", term, KindTerm, KindTermRef)
	if ambiguous {
		return p
	}
	if len(terms) == 1 {
		h := terms[0]
		switch {
		case h.Record.Kind == KindTermRef:
			where := h.Record.Target
			if origin, reg, _ := s.termOrigin(h.Record); origin != nil {
				where = reg.HandleOf(origin) + "#" + origin.ID + " of register " + reg.Scope
			}
			p.refuse(fmt.Sprintf("term %q is a reference to %s: a referenced term changes only in its origin register", term, where), "")
			return p
		case h.Origin == OriginReferenced:
			p.refuse(fmt.Sprintf("term %q is referenced from register %s (%s): it changes only in its origin register",
				term, h.Scope, hitNames(terms)[0]), "")
			return p
		case h.Origin != OriginOwn:
			p.refuse(fmt.Sprintf("term %q is a term of another register, %s (%s): it changes only in that register",
				term, h.Scope, hitNames(terms)[0]), "")
			return p
		}
	}
	return s.planSetOwn(term, assignments, check)
}
