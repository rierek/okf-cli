package glossary

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Count is the number of records of one kind.
func (r *Register) Count(kind Kind) int {
	return len(r.OfKind(kind))
}

// Pointers shows in-register IDs as Pointer does; an ID without an entry stays as it is, marked.
func (r *Register) Pointers(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		if shown, ok := r.Pointer(id); ok {
			out[i] = shown
		} else {
			out[i] = id + " (unresolved)"
		}
	}
	return out
}

// OfKind lists the records of a kind by name (case-folded); equal names, such as the empty one of
// term references, keep the order of the IDs.
func (r *Register) OfKind(kind Kind) []*Record {
	var out []*Record
	for i := range r.Records {
		if r.Records[i].Kind == kind {
			out = append(out, &r.Records[i])
		}
	}
	slices.SortStableFunc(out, func(a, b *Record) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// Markdown is the whole own register as one document: the counts, then every term, collection and
// reference once. Tombstones are left out. A parent that is a foreign draft stays out of the
// document like in every other view (R5, D62).
func (s *Set) Markdown() string {
	return s.Own.markdown(func(ids []string) []string { return s.Pointers(s.Own, ids) })
}

// markdown renders the register; parents shows the parent pointers of a term.
func (r *Register) markdown(parents func(ids []string) []string) string {
	var lines []string
	add := func(format string, a ...any) { lines = append(lines, fmt.Sprintf(format, a...)) }
	// gap is one blank line, never two in a row.
	gap := func() {
		if lines[len(lines)-1] != "" {
			add("")
		}
	}
	add("# Register %s", r.Scope)
	gap()
	add("%d terms, %d collections, %d term references, %d collection references.",
		r.Count(KindTerm), r.Count(KindCollection), r.Count(KindTermRef), r.Count(KindColRef))
	gap()
	add("## Terms")
	for _, rec := range r.OfKind(KindTerm) {
		gap()
		add("### %s", rec.Name)
		gap()
		add("`%s` · `%s` · %s", r.HandleOf(rec), rec.ID, rec.Status)
		gap()
		add("%s", rec.Summary)
		if rec.Description != "" {
			gap()
			add("%s", rec.Description)
		}
		gap()
		for _, a := range rec.Aliases {
			if a.Lang != "" {
				add("- alias: %s (%s)", a.Name, a.Lang)
			} else {
				add("- alias: %s", a.Name)
			}
		}
		if rec.LanguageNeutral {
			add("- name valid in all languages")
		}
		if len(rec.Avoid) > 0 {
			add("- avoid: %s", strings.Join(rec.Avoid, ", "))
		}
		for _, p := range parents(rec.Parents) {
			add("- parent: %s", p)
		}
		for _, ref := range rec.References {
			add("- %s: %s", ref.Type, ref.Target)
		}
	}
	gap()
	add("## Collections")
	for _, rec := range r.OfKind(KindCollection) {
		gap()
		add("### %s", rec.Name)
		gap()
		form := rec.Form
		if rec.NamesLang != "" {
			form += " · names in " + rec.NamesLang
		}
		add("`%s` · `%s` · %s", r.HandleOf(rec), rec.ID, form)
		gap()
		add("%s", rec.Summary)
		if rec.Description != "" {
			gap()
			add("%s", rec.Description)
		}
		gap()
		for _, m := range r.Pointers(rec.Members) {
			add("- member: %s", m)
		}
	}
	gap()
	add("## Term references")
	gap()
	for _, rec := range r.OfKind(KindTermRef) {
		add("- `%s` → `%s`, reach %s", rec.ID, rec.Target, cmp.Or(rec.Reach, "term"))
	}
	gap()
	add("## Collection references")
	gap()
	for _, rec := range r.OfKind(KindColRef) {
		add("- `%s`: %s → `%s`", rec.ID, rec.Name, rec.Target)
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}
