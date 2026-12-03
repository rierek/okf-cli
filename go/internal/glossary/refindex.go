package glossary

import "slices"

// targetKey names the entry a term or collection reference points straight at: the kind of the
// reference and the scope and ID of its target.
type targetKey struct {
	kind      Kind
	scope, id string
}

// refIndex is a register read for its references, once per Set, so a lookup does not scan the
// register and parse every pointer again: the references by target, the term references by the
// term they finally name (origin), and by each term whose child they name.
type refIndex struct {
	direct      map[targetKey]*Record // the first reference of each target, in register order
	byOrigin    map[*Record][]*Record // term references by origin term, in register order
	children    map[*Record][]*Record // term references by the terms their origin is a child of (D58)
	subtreeRefs []*Record             // term references of reach subtree that name a term
	via         map[*Record]*Record   // lazily: term of a branch to the first subtree reference above it
}

// refIndexOf is the reference index of register reg, built on first use.
func (s *Set) refIndexOf(reg *Register) *refIndex {
	if idx := s.refs[reg]; idx != nil {
		return idx
	}
	idx := &refIndex{direct: map[targetKey]*Record{}, byOrigin: map[*Record][]*Record{}, children: map[*Record][]*Record{}}
	for i := range reg.Records {
		ref := &reg.Records[i]
		if ref.Kind != KindTermRef && ref.Kind != KindColRef {
			continue
		}
		if m := pointer.FindStringSubmatch(ref.Target); m != nil {
			if key := (targetKey{ref.Kind, m[1], m[2]}); idx.direct[key] == nil {
				idx.direct[key] = ref
			}
		}
		if ref.Kind == KindTermRef {
			s.indexTermRef(idx, ref)
		}
	}
	if s.refs == nil {
		s.refs = map[*Register]*refIndex{}
	}
	s.refs[reg] = idx
	return idx
}

// indexTermRef files a term reference under its origin and under every term its origin is a child
// of: a parent ID of the origin names a term, itself or through term references (see pointsAt).
func (s *Set) indexTermRef(idx *refIndex, ref *Record) {
	origin, oreg, _ := s.termOrigin(ref)
	if origin == nil {
		return
	}
	idx.byOrigin[origin] = append(idx.byOrigin[origin], ref)
	if ref.Reach == ReachSubtree {
		idx.subtreeRefs = append(idx.subtreeRefs, ref)
	}
	var filed []*Record
	for _, id := range origin.Parents {
		for _, rec := range oreg.ByID(id) {
			parent := rec
			if rec.Kind == KindTermRef {
				parent, _, _ = s.termOrigin(rec)
			}
			if parent != nil && (rec.Kind == KindTerm || rec.Kind == KindTermRef) && !slices.Contains(filed, parent) {
				filed = append(filed, parent)
				idx.children[parent] = append(idx.children[parent], ref)
			}
		}
	}
}

// viaSubtree maps every term below a term reference of reach subtree to the first such reference
// in register order that brings it (see referenceTo). It reads the branches without their
// visibility rule.
func (idx *refIndex) viaSubtree(s *Set) map[*Record]*Record {
	if idx.via == nil {
		idx.via = map[*Record]*Record{}
		for _, ref := range idx.subtreeRefs {
			origin, oreg, _ := s.termOrigin(ref)
			for _, d := range s.branchOf(origin, oreg).all {
				if idx.via[d] == nil {
					idx.via[d] = ref
				}
			}
		}
	}
	return idx.via
}
