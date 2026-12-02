package glossary

import (
	"fmt"
	"strings"
)

// FormField is one field of the edit form of a term: a field that `set` changes, with its value in
// the text `set` reads back. A form sends only the fields whose text the author changed, so a
// field that is not touched never passes through this text.
type FormField struct {
	Name  string
	Value string
}

// FormFields are the fields a form offers for an own term, in the order of `settable` and then the
// enumeration fields of the schema extension. The name is not one of them: only rename changes it.
func (s *Set) FormFields(rec *Record) []FormField {
	aliases := make([]string, len(rec.Aliases))
	for i, a := range rec.Aliases {
		aliases[i] = a.Name
		if a.Lang != "" {
			aliases[i] += "@" + a.Lang
		}
	}
	references := make([]string, len(rec.References))
	for i, r := range rec.References {
		references[i] = r.Type + "=" + r.Target
	}
	fields := []FormField{
		{"summary", rec.Summary},
		{"description", rec.Description},
		{"status", rec.Status},
		{"aliases", strings.Join(aliases, ", ")},
		{"language_neutral", fmt.Sprint(rec.LanguageNeutral)},
		{"parents", strings.Join(s.Own.Pointers(rec.Parents), ", ")},
		{"avoid", strings.Join(rec.Avoid, ", ")},
		{"references", strings.Join(references, ", ")},
	}
	for _, f := range s.Own.schema().Kinds[KindTerm] {
		if f.Ext && f.Type == "enum" {
			value, _ := rec.Extra[f.Name].(string)
			fields = append(fields, FormField{f.Name, value})
		}
	}
	return fields
}
