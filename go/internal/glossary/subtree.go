package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// ReachSubtree is the reach of a term reference that brings its term and every descendant in the
// current state of the origin register (D56, R44).
const ReachSubtree = "subtree"

// parentIndex is a register read for its hierarchy: the terms below each ID, and the IDs under
// which a term can be a parent (its own, and those of the term references that name it).
type parentIndex struct {
	children map[string][]*Record
	named    map[*Record][]string
}

func (s *Set) parentIndexOf(reg *Register) *parentIndex {
	if idx := s.indexes[reg]; idx != nil {
		return idx
	}
	idx := &parentIndex{children: map[string][]*Record{}, named: map[*Record][]string{}}
	for i := range reg.Records {
		rec := &reg.Records[i]
		switch rec.Kind {
		case KindTerm:
			idx.named[rec] = append(idx.named[rec], rec.ID)
			for _, id := range rec.Parents {
				idx.children[id] = append(idx.children[id], rec)
			}
		case KindTermRef:
			if origin, _, _ := s.termOriginIn(rec, true); origin != nil {
				idx.named[origin] = append(idx.named[origin], rec.ID)
			}
		}
	}
	if s.indexes == nil {
		s.indexes = map[*Register]*parentIndex{}
	}
	s.indexes[reg] = idx
	return idx
}

// subtree is the branch below a term: its descendants in the origin as it stands, and the ones in
// view (see visibleSubtree).
type subtree struct {
	all     []*Record
	has     map[*Record]bool
	visible []*Record
}

// branchOf computes the subtree of a term of register reg once per Set: the descendants by the
// parent links of that register, where a parent may be the term itself or a term reference of reg
// that names it. It reads the origin as it stands and holds no visibility rule. A cycle that was
// written by hand ends the walk.
func (s *Set) branchOf(term *Record, reg *Register) *subtree {
	if b := s.subtrees[term]; b != nil {
		return b
	}
	idx := s.parentIndexOf(reg)
	b := &subtree{has: map[*Record]bool{}}
	seen := map[*Record]bool{term: true}
	for queue := []*Record{term}; len(queue) > 0; queue = queue[1:] {
		for _, id := range idx.named[queue[0]] {
			for _, child := range idx.children[id] {
				if !seen[child] {
					seen[child] = true
					b.all = append(b.all, child)
					b.has[child] = true
					queue = append(queue, child)
				}
			}
		}
	}
	if s.subtrees == nil {
		s.subtrees = map[*Record]*subtree{}
	}
	s.subtrees[term] = b // before the visibility test: foreignOrigin asks inSubtree again
	for _, rec := range b.all {
		if _, ok := s.foreignOrigin(rec, true); ok {
			b.visible = append(b.visible, rec)
		}
	}
	return b
}

// inSubtree reports whether rec lies below term in the origin register reg.
func (s *Set) inSubtree(term *Record, reg *Register, rec *Record) bool {
	return s.branchOf(term, reg).has[rec]
}

// visibleSubtree lists the descendants of a term as the own register sees them: a foreign draft is
// no part of it (R5, D62). The caller must not change the slice.
func (s *Set) visibleSubtree(term *Record, reg *Register) []*Record {
	return s.branchOf(term, reg).visible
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

// pickDirect is Register.pick for a role the own register fills with its own entries. Where term
// references are allowed, a foreign term stands in for its direct term reference (R44): the query
// that names the term of another register finds the own entry that points straight at it. A term
// that the own register reaches only through a subtree, or not at all, is refused with the way to
// reference it.
func (s *Set) pickDirect(role, q string, of []Kind) (*Record, string) {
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
	return origin != nil && (origin == term || (ref.Reach == ReachSubtree && s.inSubtree(origin, reg, term)))
}
