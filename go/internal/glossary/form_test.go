package glossary

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The ordered form follows the core schema (core-schema.toml of the lab): a collection reads
// name, summary, description, members, form, names_lang; a term has language_neutral after the
// aliases; an extension field comes last.
func TestRecordObjKeyOrderFollowsTheCoreSchema(t *testing.T) {
	keys := func(rec Record) []string {
		var out []string
		for _, f := range rec.Obj() {
			out = append(out, f.Key)
		}
		return out
	}
	collection := Record{ID: "1", Kind: KindCollection, Handle: "h", Name: "N", Summary: "S", Description: "D",
		Members: []string{"a"}, Form: "list", NamesLang: "de"}
	if got, want := keys(collection), strings.Fields("id handle kind name summary description members form names_lang"); !slices.Equal(got, want) {
		t.Errorf("collection: %v, want %v", got, want)
	}
	term := Record{ID: "1", Kind: KindTerm, Handle: "h", Name: "N", Aliases: []Alias{{Name: "a"}}, LanguageNeutral: true,
		Summary: "S", Description: "D", Status: "draft", Parents: []string{"a"}, Avoid: []string{"b"},
		References: []Reference{{"code", "x"}}, Extra: map[string]any{"zz": 1, "aa": 2}}
	if got, want := keys(term), strings.Fields("id handle kind name aliases language_neutral summary description status parents avoid references aa zz"); !slices.Equal(got, want) {
		t.Errorf("term: %v, want %v", got, want)
	}
	if got, want := keys(Record{ID: "1", Kind: KindTermRef, Target: "t", Reach: "term"}), strings.Fields("id kind target reach"); !slices.Equal(got, want) {
		t.Errorf("termref: %v, want %v", got, want)
	}
}

// fieldOrder is the one list: it names every typed field of Record, so no field is dropped from
// the ordered form or taken for an extension field.
func TestFieldOrderCoversEveryTypedField(t *testing.T) {
	var tags []string
	typ := reflect.TypeOf(Record{})
	for i := range typ.NumField() {
		if tag, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ","); tag != "" && tag != "-" {
			tags = append(tags, tag)
		}
	}
	if a, b := slices.Sorted(slices.Values(tags)), slices.Sorted(slices.Values(fieldOrder)); !slices.Equal(a, b) {
		t.Errorf("Record fields %v, fieldOrder %v", a, b)
	}
}

// The order of the core file (core-schema.toml, embedded for validate) decides: the fields of every
// kind appear in fieldOrder in the sequence the schema lists them.
func TestFieldOrderFollowsTheEmbeddedCoreSchema(t *testing.T) {
	for kind, fields := range CoreSchema().Kinds {
		last := -1
		for _, f := range fields {
			i := slices.Index(fieldOrder, f.Name)
			if i < 0 || i < last {
				t.Errorf("kind %s: field %s is missing from fieldOrder or out of the schema's order", kind, f.Name)
			}
			last = i
		}
	}
}
