package glossary

import (
	"cmp"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// Rendered is the content of one glossary block (R19, R31): one line per term, each ending in
// "\n", a table behind its header. Missing lists the scopes of the registers that a term reference
// of the collection needs and the host does not give: Text then lacks their terms, so no caller
// may write it into a document. Fallback lists the names of the shown terms that have no alias in
// the language of the collection and are not flagged language-neutral: they show in the language
// of the register (D54, D63); empty when the collection names no language.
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

// Collection finds the one collection of the register that a query names: name, alias, handle or
// ID. A query that finds none or several is invalid input.
func (r *Register) Collection(query string) (*Record, error) {
	col, problem := r.pick("collection", query, []Kind{KindCollection})
	if problem != "" {
		return nil, okferr.New(okferr.InvalidInput, problem)
	}
	return col, nil
}

type shownKey struct{ scope, id string }

// Render renders a collection of the own register as the content of a block: its terms (nested
// collections and descendants resolved, each term once), in the form of the outermost collection,
// sorted by shown name. An own term shows in any status; a term of another register shows only
// when foreignOrigin lets it into view, never as a draft (R5, D62). A term reference whose
// register the host does not give is not shown and is reported in Missing.
func (s *Set) Render(col *Record) Rendered {
	res := s.Own.Resolve(col)
	var out Rendered
	var shown []shownTerm
	seen := map[shownKey]bool{} // two term references may point at one term
	for _, rec := range res.Terms {
		if rec.Kind != KindTermRef {
			shown = append(shown, shownTerm{rec, s.Own})
			continue
		}
		target, reg, missing := s.termRefTarget(rec)
		if missing != "" && !slices.Contains(out.Missing, missing) {
			out.Missing = append(out.Missing, missing)
		}
		if target == nil {
			continue
		}
		if _, ok := s.foreignOrigin(target, true); ok && !seen[shownKey{reg.Scope, target.ID}] {
			seen[shownKey{reg.Scope, target.ID}] = true
			shown = append(shown, shownTerm{target, reg})
		}
	}
	slices.Sort(out.Missing)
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

// termRefTarget is the term of another register that a term reference points at, with its
// register. It has no target when the register holds no such term; missing is then the scope of
// the register when the set does not hold it at all.
func (s *Set) termRefTarget(ref *Record) (rec *Record, reg *Register, missing string) {
	m := pointer.FindStringSubmatch(ref.Target)
	if m == nil {
		return nil, nil, ""
	}
	i := slices.IndexFunc(s.Others, func(r *Register) bool { return r.Scope == m[1] })
	if i < 0 {
		return nil, nil, m[1]
	}
	for _, rec := range s.Others[i].ByID(m[2]) {
		if rec.Kind == KindTerm {
			return rec, s.Others[i], ""
		}
	}
	return nil, nil, ""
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
