package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// ReachSubtree is the reach of a term reference that brings its term and every descendant in the
// current state of the origin register (D56, R44).
const ReachSubtree = "subtree"

// subtreeOf lists the descendants of a term of register reg, by the parent links of that register:
// a parent may be the term itself or a term reference of reg that names it. It reads the origin as
// it stands and holds no visibility rule: a caller that shows the terms goes through
// visibleSubtree. A cycle that was written by hand ends the walk.
func (s *Set) subtreeOf(term *Record, reg *Register) []*Record {
	children := map[string][]*Record{}
	named := map[*Record][]string{} // the IDs under which a term can be a parent: its own, and its references
	for i := range reg.Records {
		rec := &reg.Records[i]
		switch rec.Kind {
		case KindTerm:
			named[rec] = append(named[rec], rec.ID)
			for _, id := range rec.Parents {
				children[id] = append(children[id], rec)
			}
		case KindTermRef:
			if origin, _, _ := s.termOriginIn(rec, true); origin != nil {
				named[origin] = append(named[origin], rec.ID)
			}
		}
	}
	seen := map[*Record]bool{term: true}
	var out []*Record
	for queue := []*Record{term}; len(queue) > 0; queue = queue[1:] {
		for _, id := range named[queue[0]] {
			for _, child := range children[id] {
				if !seen[child] {
					seen[child] = true
					out = append(out, child)
					queue = append(queue, child)
				}
			}
		}
	}
	return out
}

// visibleSubtree is subtreeOf as the own register sees it: a foreign draft is no part of it
// (R5, D62).
func (s *Set) visibleSubtree(term *Record, reg *Register) []*Record {
	return slices.DeleteFunc(s.subtreeOf(term, reg), func(rec *Record) bool {
		_, ok := s.foreignOrigin(rec, true)
		return !ok
	})
}

// ownRefsTo lists the term references of the own register whose origin is the term, direct or
// through a chain.
func (s *Set) ownRefsTo(term *Record) []*Record {
	var out []*Record
	for i := range s.Own.Records {
		if own := &s.Own.Records[i]; own.Kind == KindTermRef {
			if origin, _, _ := s.termOrigin(own); origin == term {
				out = append(out, own)
			}
		}
	}
	return out
}

// pickOwn is Register.pick for a role the own register fills with its own entries. Where term
// references are allowed, a foreign term stands in for its direct term reference (R44): the query
// that names the term of another register finds the own entry that points straight at it. A term
// that the own register reaches only through a subtree, or not at all, is refused with the way to
// reference it.
func (s *Set) pickOwn(role, q string, of []Kind) (*Record, string) {
	rec, problem := s.Own.pick(role, q, of)
	if problem == "" || !slices.Contains(of, KindTermRef) || len(s.Own.Lookup(q).Hits) > 0 {
		return rec, problem
	}
	var hits []Hit
	for _, h := range s.Lookup(q, true).Hits {
		if h.Origin != OriginOwn && h.Record.Kind == KindTerm {
			hits = append(hits, h)
		}
	}
	switch len(hits) {
	case 0:
		return nil, problem
	case 1:
	default:
		return nil, fmt.Sprintf("%s %q is ambiguous: %s", role, q, strings.Join(hitNames(hits), ", "))
	}
	h := hits[0]
	if direct := s.directReference(h.Record); direct != nil {
		return direct, ""
	}
	how := "does not reference it"
	if via, _ := s.referenceTo(h.Record); via != nil {
		how = fmt.Sprintf("reaches it only through the subtree of reference %s", via.ID)
	}
	return nil, fmt.Sprintf("%s %q is the term %s#%s of register %s and the own register %s: reference it first (okf glossary reference %s)",
		role, q, h.Handle, h.Record.ID, h.Scope, how, h.Handle)
}

// Pointers shows the in-register pointers of reg as Register.Pointers does and leaves out a term of
// another register that stays out of view: a foreign draft is no parent, member or neighbour
// anyone else may see (R5, D62). A term reference counts as the term it names.
func (s *Set) Pointers(reg *Register, ids []string) []string {
	return reg.Pointers(slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		for _, rec := range reg.ByID(id) {
			term, termReg := rec, reg
			if rec.Kind == KindTermRef {
				term, termReg, _ = s.termOrigin(rec)
			}
			if term != nil && term.Kind == KindTerm && termReg != s.Own {
				if _, ok := s.foreignOrigin(term, true); !ok {
					return true
				}
			}
		}
		return false
	}))
}

// brings reports whether the term reference of the own register takes in the term: it names the
// term, or its reach `subtree` holds the term in a branch.
func (s *Set) brings(ref, term *Record) bool {
	origin, reg, _ := s.termOrigin(ref)
	return origin != nil && (origin == term || (ref.Reach == ReachSubtree && slices.Contains(s.subtreeOf(origin, reg), term)))
}
