package glossary

// IndexEntry is one term of the term index.
type IndexEntry struct {
	Record   *Record
	Register *Register // the register the term was read from
	Handle   string
	Scope    string
	Origin   string // OriginOwn, or the origin foreignOrigin gives a foreign term
}

// Index is the compact term index of the own register: its terms in the order of the file (ID
// order), drafts included; then the terms of the other registers that the own register references
// (origin referenced), each register in turn in ID order. What foreignOrigin keeps out of view stays
// out: a foreign draft (R5), an unreferenced foreign term (D40, D95). Collections, references and
// tombstones are no terms.
func (s *Set) Index() []IndexEntry {
	var out []IndexEntry
	for _, reg := range append([]*Register{s.Own}, s.Others...) {
		origin := OriginOwn
		for i := range reg.Records {
			rec := &reg.Records[i]
			if rec.Kind != KindTerm {
				continue
			}
			if reg != s.Own {
				var ok bool
				if origin, ok = s.foreignOrigin(rec, false); !ok {
					continue
				}
			}
			out = append(out, IndexEntry{Record: rec, Register: reg, Handle: reg.HandleOf(rec), Scope: reg.Scope, Origin: origin})
		}
	}
	return out
}
