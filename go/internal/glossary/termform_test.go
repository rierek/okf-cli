package glossary

import (
	"strings"
	"testing"
)

// The text of a form field is the text `set` reads back: setting every field of a term to its own
// form text changes nothing and refuses nothing. (status draft is no set value, and a parent that is a
// term reference needs its register; a form never sends a field the author left alone.) The name is no form field.
func TestFormFieldsReadBackAsTheSameTerm(t *testing.T) {
	reg, _ := fixture(t)
	reg.File = "b/register.jsonl"
	set := solo(reg)
	for _, rec := range reg.OfKind(KindTerm) {
		var assignments []string
		for _, f := range set.FormFields(rec) {
			if f.Name == "name" {
				t.Fatalf("%s: the form offers the name", rec.Name)
			}
			if f.Name == "status" && f.Value == StatusDraft {
				continue
			}
			if f.Name == "parents" && strings.Contains(f.Value, "#") {
				continue // a term reference to a register this one-register set lacks: the TUI test has both
			}
			assignments = append(assignments, f.Name+"="+f.Value)
		}
		p := set.PlanSet(rec.ID, assignments, nil)
		if p.Refused() || len(p.Changes) != 0 {
			t.Errorf("%s: refusals %v, changes %d, want none (assignments %q)", rec.Name, p.Refusals, len(p.Changes), assignments)
		}
	}
}
