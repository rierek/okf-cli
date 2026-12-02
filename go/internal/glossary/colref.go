package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// planColRef finishes PlanReference for a collection of another register (R20, D61, D71): an
// own entry with its own ID, its own name (default the foreign name) and the handle of that name,
// pointing at the foreign collection. The name is fixed once it is written: the verb run again
// for the target accepts no name, the stored one or the foreign one, and refuses another. The
// name must not repeat a handle of the own register. A target that reaches an own collection
// through collection references is refused: the pair would nest each other across registers (R18).
func (s *Set) planColRef(p *Plan, h Hit, name string, check DependentCheck) *Plan {
	target := hitNames([]Hit{h})[0]
	if own := s.directReference(h.Record); own != nil {
		if name != "" && Slug(name) != Slug(own.Name) && Slug(name) != Slug(h.Record.Name) {
			p.refuse(fmt.Sprintf("%s is already referenced as %q (%s): the name is fixed", target, own.Name, s.Own.HandleOf(own)), "")
			return p
		}
		p.Terms = s.colrefBrings(own)
		return p
	}
	if back := s.ownReached(h); back != nil {
		p.refuse(fmt.Sprintf("%s reaches %s of the own register: its reference would close a cycle of collections across registers",
			target, s.Own.HandleOf(back)), "")
		return p
	}
	if name == "" {
		name = h.Record.Name
	}
	rec := Record{Kind: KindColRef, Name: p.normName(name), Target: h.Handle + "#" + h.Record.ID}
	rec.Handle = s.Own.HandleOf(&rec)
	p.refuseCollectionSlug(rec.Name, "")
	id, ok := p.freeID()
	if !ok {
		p.refuse("the register has no free ID left", "")
	}
	if len(p.Refusals) > 0 {
		return p
	}
	rec.ID = id
	p.Terms = s.colrefBrings(&rec)
	p.Changes = append(p.Changes, Change{Op: OpAdd, ID: id, Entry: &rec})
	p.check(check)
	return p
}

// colrefBrings are the handles of the terms a collection reference shows, sorted.
func (s *Set) colrefBrings(ref *Record) []string {
	shown, _ := s.shownTerms(s.Resolve(ref))
	out := make([]string, len(shown))
	for i, t := range shown {
		out[i] = t.reg.HandleOf(t.rec)
	}
	slices.Sort(out)
	return out
}

// reachedCollections are the collections that start holds, itself included, through nested
// collections and collection references, across the registers of the set. Each is walked once, so
// a cycle that was written by hand ends the walk. A reference to a register the set lacks ends it.
func (s *Set) reachedCollections(reg *Register, start *Record) map[shownKey]bool {
	seen := map[shownKey]bool{}
	var walk func(reg *Register, c *Record)
	walk = func(reg *Register, c *Record) {
		key := shownKey{reg.Scope, c.ID}
		if seen[key] {
			return
		}
		seen[key] = true
		if c.Kind == KindColRef {
			if m := pointer.FindStringSubmatch(c.Target); m != nil && m[1] == s.Own.Scope { // back into the own register
				for _, t := range s.Own.ByID(m[2]) {
					if t.Kind == KindCollection {
						walk(s.Own, t)
					}
				}
			} else if t, treg, _ := s.origin(c, KindCollection, KindColRef); t != nil {
				walk(treg, t)
			}
			return
		}
		for _, id := range c.Members {
			for _, m := range reg.ByID(id) {
				if m.Kind == KindCollection || m.Kind == KindColRef {
					walk(reg, m)
				}
			}
		}
	}
	walk(reg, start)
	return seen
}

// ownReached is the own collection (lowest ID) that the foreign collection of the hit holds
// through collection references, nil when there is none.
func (s *Set) ownReached(h Hit) *Record {
	var back *Record
	for key := range s.reachedCollections(h.Register, h.Record) {
		if key.scope != s.Own.Scope {
			continue
		}
		for _, rec := range s.Own.ByID(key.id) {
			if rec.Kind == KindCollection && (back == nil || strings.Compare(rec.ID, back.ID) < 0) {
				back = rec
			}
		}
	}
	return back
}

// addColRefs adds to a resolution what its collection references bring (R21, D70): the members of
// each origin collection, nested collections and chains of references resolved, without the
// drafts of the origin (shownIn); then the own children of every term that way reached, found
// through the term references of the own register that point at it. A collection that is itself
// a collection reference takes the presentation of its origin.
func (s *Set) addColRefs(col *Record, res *Resolution) {
	walked := map[shownKey]bool{}
	reached := map[shownKey]bool{}
	for queue := res.colrefs; len(queue) > 0; queue = queue[1:] {
		ref := queue[0]
		target, reg, gone := s.origin(ref, KindCollection, KindColRef)
		if gone != "" && gone != s.Own.Scope && !slices.Contains(res.missing, gone) {
			res.missing = append(res.missing, gone)
		}
		if target == nil || walked[shownKey{reg.Scope, target.ID}] {
			continue
		}
		if _, ok := s.foreignOrigin(target, true); !ok {
			continue
		}
		walked[shownKey{reg.Scope, target.ID}] = true
		if ref == col {
			res.Form, res.NamesLang = target.Form, target.NamesLang
			if res.Form == "" {
				res.Form = FormList
			}
		}
		sub := reg.resolve(target, nil)
		shown, missing := s.shownIn(reg, sub.Terms, reached)
		res.foreign = append(res.foreign, shown...)
		for _, scope := range missing {
			if !slices.Contains(res.missing, scope) {
				res.missing = append(res.missing, scope)
			}
		}
		queue = append(queue, sub.colrefs...)
	}
	var via []string
	for i := range s.Own.Records {
		own := &s.Own.Records[i]
		if own.Kind != KindTermRef {
			continue
		}
		if term, reg, _ := s.termOrigin(own); term != nil && reached[shownKey{reg.Scope, term.ID}] {
			via = append(via, own.ID)
		}
	}
	if len(via) == 0 {
		return
	}
	for _, rec := range s.Own.resolve(&Record{Members: via}, s.chainChildren).Terms {
		if !slices.ContainsFunc(res.Terms, func(t *Record) bool { return t.ID == rec.ID }) {
			res.Terms = append(res.Terms, rec)
		}
	}
	slices.SortFunc(res.Terms, func(a, b *Record) int { return strings.Compare(a.ID, b.ID) })
}
