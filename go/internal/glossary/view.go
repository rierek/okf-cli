package glossary

// Read-only accessors for a reader that draws the register as a tree (the TUI): each exports a
// rule the core already holds, so the reader never rebuilds visibility, origin or counting.

// ShownTerm is one term a resolution shows: the record and the register it was read from.
type ShownTerm struct {
	Record   *Record
	Register *Register
}

// ShownTerms are the terms a resolution shows (see shownTerms): the one counting of render and of
// the membership plans. Missing lists the scopes of the registers a reference needs and the set
// lacks.
func (s *Set) ShownTerms(res Resolution) (shown []ShownTerm, missing []string) {
	terms, missing := s.shownTerms(res)
	shown = make([]ShownTerm, len(terms))
	for i, t := range terms {
		shown[i] = ShownTerm{t.rec, t.reg}
	}
	return shown, missing
}

// TermOrigin follows a term reference to the term it finally names (see termOrigin): the term and
// its register, or the scope of the register the set lacks (empty when the entry does not exist).
func (s *Set) TermOrigin(ref *Record) (rec *Record, reg *Register, missing string) {
	return s.termOrigin(ref)
}

// CollectionOrigin follows a collection reference to the collection it finally names (see origin):
// the collection and its register, or the scope of the register the set lacks (empty when the entry
// does not exist or the chain loops).
func (s *Set) CollectionOrigin(ref *Record) (rec *Record, reg *Register, missing string) {
	return s.origin(ref, KindCollection, KindColRef)
}

// Origin is the visibility rule of a term of another register (see foreignOrigin): its origin, or
// false when it stays out of view. reachable lets the unreferenced ones in as available.
func (s *Set) Origin(rec *Record, reachable bool) (origin string, ok bool) {
	return s.foreignOrigin(rec, reachable)
}
