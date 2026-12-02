package glossary

// StatusDraft is the status of a term its register has not published (R5).
const StatusDraft = "draft"

// IndexEntry is one term of the term index.
type IndexEntry struct {
	Record   *Record
	Register *Register // the register the term was read from
	Handle   string
	Scope    string
	Origin   string // OriginOwn or OriginReferenced
}

// Index is the compact term index of the own register: its terms in the order of the file (ID
// order), drafts included; then the terms of the other registers that the own register references
// (origin referenced), each register in turn in ID order, foreign drafts left out (R5). Collections,
// references and tombstones are no terms. An unreferenced foreign term is never listed (D40, D95).
// At a KC root the own register is empty and so is the index.
func (s *Set) Index() []IndexEntry {
	var out []IndexEntry
	for _, reg := range append([]*Register{s.Own}, s.Others...) {
		for i := range reg.Records {
			rec := &reg.Records[i]
			origin := OriginOwn
			if reg != s.Own {
				origin = OriginReferenced
			}
			switch {
			case rec.Kind != KindTerm:
				continue
			case reg != s.Own && (rec.Status == StatusDraft || !s.references(rec)):
				continue
			}
			out = append(out, IndexEntry{Record: rec, Register: reg, Handle: reg.HandleOf(rec), Scope: reg.Scope, Origin: origin})
		}
	}
	return out
}
