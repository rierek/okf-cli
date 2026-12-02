package glossary

import (
	"cmp"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// Rendered is the content of one glossary block (R19, R31): one line per term, each ending in
// "\n", a table behind its header. Missing lists the scopes of the registers that a term reference
// or collection reference of the collection needs and the host does not give: Text then lacks
// their terms, so no caller may write it into a document. Fallback lists the names of the shown
// terms that have no alias in the language of the collection and are not flagged language-neutral:
// they show in the language of the register (D54, D63); empty when the collection names no
// language.
type Rendered struct {
	Text     string
	Missing  []string
	Fallback []string
}

// shownTerm is one term of a block: the record and the register it was read from.
type shownTerm struct {
	rec *Record
	reg *Register
}

// Collection finds the one collection or collection reference of the register that a query names:
// name, alias, handle or ID. A query that finds none or several is invalid input.
func (r *Register) Collection(query string) (*Record, error) {
	col, problem := r.pick("collection", query, []Kind{KindCollection, KindColRef})
	if problem != "" {
		return nil, okferr.New(okferr.InvalidInput, problem)
	}
	return col, nil
}

type shownKey struct{ scope, id string }

// shownTerms are the terms a resolution shows, in the order of the resolution: an own term in any
// status, a term reference as the term it points at, once by origin and only when foreignOrigin
// lets it into view (never a foreign draft, R5, D62), with its branch for reach `subtree`; then
// the terms of other registers that its collection references bring. missing lists, sorted, the
// scopes of the registers a reference needs and the set does not hold. Render and the membership
// plans both count through it, so they agree.
func (s *Set) shownTerms(res Resolution) (shown []shownTerm, missing []string) {
	seen := map[shownKey]bool{} // two references may point at one term
	shown, missing = s.shownIn(s.Own, res.Terms, seen)
	for _, t := range res.foreign {
		if key := (shownKey{t.reg.Scope, t.rec.ID}); !seen[key] {
			seen[key] = true
			shown = append(shown, t)
		}
	}
	for _, scope := range res.missing {
		if !slices.Contains(missing, scope) {
			missing = append(missing, scope)
		}
	}
	slices.Sort(missing)
	return shown, missing
}

// shownIn shows the terms and term references that a collection of register reg reaches. A term of
// the own register shows in any status, also when a term reference of another register points back
// at it; one of another register only when foreignOrigin lets it into view. A term shows once
// (seen). missing lists the scopes of the registers a term reference needs and the set lacks.
func (s *Set) shownIn(reg *Register, recs []*Record, seen map[shownKey]bool) (shown []shownTerm, missing []string) {
	for _, rec := range recs {
		target, treg := rec, reg
		if rec.Kind == KindTermRef {
			var gone string
			target, treg, gone = s.termOrigin(rec)
			if gone != "" && !slices.Contains(missing, gone) {
				missing = append(missing, gone)
			}
		}
		if target == nil {
			continue
		}
		if !s.inView(target) {
			continue
		}
		brought := []*Record{target}
		if rec.Reach == ReachSubtree { // the branch below the term, as far as it is in view (R44)
			brought = append(brought, s.visibleSubtree(target, treg)...)
		}
		for _, term := range brought {
			if key := (shownKey{treg.Scope, term.ID}); !seen[key] {
				seen[key] = true
				shown = append(shown, shownTerm{term, treg})
			}
		}
	}
	return shown, missing
}

// Render renders a collection of the own register as the content of a block: its terms (nested
// collections and descendants resolved, each term once), in the form of the outermost collection,
// sorted by shown name. An own term shows in any status; a term of another register shows only
// when foreignOrigin lets it into view, never as a draft (R5, D62). Below a term reference, reach
// `term` brings the referenced children in an unbroken chain (D58). A term reference or
// collection reference whose register the host does not give shows nothing and is reported in
// Missing.
func (s *Set) Render(col *Record) Rendered {
	res := s.Resolve(col)
	shown, missing := s.shownTerms(res)
	out := Rendered{Missing: missing}
	label := func(t shownTerm) string { return nameIn(t.rec, res.NamesLang) }
	slices.SortStableFunc(shown, func(a, b shownTerm) int {
		return cmp.Compare(strings.ToLower(label(a)), strings.ToLower(label(b)))
	})
	if res.NamesLang != "" {
		for _, t := range shown {
			if _, ok := aliasIn(t.rec, res.NamesLang); !ok && !t.rec.LanguageNeutral {
				out.Fallback = append(out.Fallback, t.rec.Name)
			}
		}
	}
	var lines []string
	if res.Form == FormTable {
		lines = append(lines, "| Term | Summary | Status |", "| --- | --- | --- |")
	}
	for _, t := range shown {
		name := "**" + label(t) + "**"
		if t.reg != s.Own {
			name += " _(" + t.reg.Scope + ")_"
		}
		summary := strings.Join(strings.Fields(t.rec.Summary), " ")
		if res.Form == FormTable {
			lines = append(lines, "| "+cell(name)+" | "+cell(summary)+" | "+t.rec.Status+" |")
		} else if summary != "" {
			lines = append(lines, "- "+name+" — "+summary)
		} else {
			lines = append(lines, "- "+name)
		}
	}
	for _, l := range lines {
		out.Text += l + "\n"
	}
	return out
}

// nameIn is the name a term shows in a language: the alias of that language when there is one,
// else the name, which is in the language of the register (D54). No language shows the name.
func nameIn(rec *Record, lang string) string {
	if a, ok := aliasIn(rec, lang); ok {
		return a.Name
	}
	return rec.Name
}

// aliasIn is the alias of a term in a language, if it has one.
func aliasIn(rec *Record, lang string) (Alias, bool) {
	for _, a := range rec.Aliases {
		if lang != "" && a.Lang == lang {
			return a, true
		}
	}
	return Alias{}, false
}

// cell is text for a table cell: a pipe would end the cell.
func cell(text string) string { return strings.ReplaceAll(text, "|", `\|`) }
