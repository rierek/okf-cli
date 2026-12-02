package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// formNames are the names of the fields of a form.
func formNames(fields []FormField) []string {
	var out []string
	for _, f := range fields {
		out = append(out, f.Name)
	}
	return out
}

// readsBack sets every field of the term to its own form text; the plan must change and refuse
// nothing. Status draft is no set value, and a form never sends a field the author left alone.
func readsBack(t *testing.T, set *Set, rec *Record) {
	t.Helper()
	var assignments []string
	for _, f := range set.FormFields(rec) {
		if f.Name == "status" && f.Value == StatusDraft {
			continue
		}
		assignments = append(assignments, f.Name+"="+f.Value)
	}
	if p := set.PlanSet(rec.ID, assignments, nil); p.Refused() || len(p.Changes) != 0 {
		t.Errorf("%s: refusals %v, changes %d, want none (assignments %q)", rec.Name, p.Refusals, len(p.Changes), assignments)
	}
}

// The form fields are the fields `set` changes, in that order, and never the name; the text of each
// is the text `set` reads back, for every term of the fixture register.
func TestFormFieldsAreTheSettableFieldsAndReadBack(t *testing.T) {
	reg, _ := fixture(t)
	reg.File = "b/register.jsonl"
	set := solo(reg)
	for _, rec := range reg.OfKind(KindTerm) {
		if got := formNames(set.FormFields(rec)); !slices.Equal(got, settable) {
			t.Errorf("%s: fields %v, want %v", rec.Name, got, settable)
		}
		if rec.Name == "okf.toml" { // its parent is a term reference to a register this set lacks: see below
			continue
		}
		readsBack(t, set, rec)
	}
}

// A term reference as a parent and the enumeration field `part` of the schema extension are form
// fields too, and read back: the parent as the target of its reference, the value as its pointer.
func TestFormFieldsOfATermWithAReferenceParentAndAnEnumField(t *testing.T) {
	root := enumRoot(t, childField, refA, refA)
	file := filepath.Join(root, "ham.jsonl")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	with := strings.Replace(string(data), `"status": "approved", "part"`, `"status": "approved", "parents": ["aaaa"], "part"`, 1)
	if with == string(data) {
		t.Fatal("fixture has no place for the parent")
	}
	if err := os.WriteFile(file, []byte(with), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	rec := set.Own.ByID("1b01")[0]
	fields := set.FormFields(rec)
	if want := append(slices.Clone(settable), "part"); !slices.Equal(formNames(fields), want) {
		t.Errorf("fields %v, want %v", formNames(fields), want)
	}
	for _, f := range fields {
		if f.Name == "parents" && f.Value != refA || f.Name == "part" && f.Value != refA {
			t.Errorf("%s = %q, want %q", f.Name, f.Value, refA)
		}
	}
	readsBack(t, set, rec)
}
