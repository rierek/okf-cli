package glossarycmd_test

import (
	"strings"
	"testing"
)

func TestSetChangesTwoFieldsInOneWrite(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	out := run(t, root, "set", "Template", "summary=A form.", "aliases=Vorlage@de,Schablone")
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "changed demo.trm.template#7b08  term  approved\n") {
		t.Fatalf("set prints the change: %s", out)
	}
	oldLines, newLines := strings.Split(before, "\n"), strings.Split(registerFile(t, root), "\n")
	var changed []int
	for i := range oldLines {
		if oldLines[i] != newLines[i] {
			changed = append(changed, i)
		}
	}
	if len(newLines) != len(oldLines) || len(changed) != 1 ||
		!strings.Contains(newLines[changed[0]], `"aliases": [{"name": "Vorlage", "lang": "de"}, {"name": "Schablone"}], "summary": "A form."`) {
		t.Errorf("both fields in one replaced line, every other line as it was: %v\n%s", changed, registerFile(t, root))
	}
	if show := run(t, root, "show", "Vorlage"); !strings.Contains(show, "demo.trm.template#7b08") {
		t.Errorf("show finds the term by its new alias: %s", show)
	}
}

func TestSetDryRunWritesNothingAndJSONIsThePlan(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	golden(t, "set-dry-run", run(t, root, "set", "Pattern", "status=approved", "--dry-run"))
	env := envelopeOf(t, run(t, root, "set", "Pattern", "status=approved", "--dry-run", "--json"))
	plan := env["data"].(map[string]any)
	change := plan["changes"].([]any)[0].(map[string]any)
	if registerFile(t, root) != before || plan["applied"] != false || change["op"] != "replace" ||
		change["entry"].(map[string]any)["status"] != "approved" {
		t.Errorf("a dry run plans the replacement and writes nothing: %v", env)
	}
	env = envelopeOf(t, run(t, root, "set", "Pattern", "status=approved", "--json"))
	if env["data"].(map[string]any)["applied"] != true || registerFile(t, root) == before {
		t.Errorf("a real run applies the plan: %v", env)
	}
}

func TestSetRefusalsExitNonZeroAndWriteNothing(t *testing.T) {
	for name, args := range map[string][]string{
		"set-refused-system":     {"set", "Root", "handle=x", "kind=x", "name=x"},
		"set-refused-status":     {"set", "Root", "status=draft"},
		"set-refused-deprecated": {"set", "Root", "status=deprecated"},
		"set-refused-alias":      {"set", "Root", "aliases=Template"},
		"set-refused-avoid":      {"set", "Template", "avoid=base dir", "--json"},
	} {
		t.Run(name, func(t *testing.T) {
			root := rootCopy(t, "root")
			before := registerFile(t, root)
			got := run(t, root, args...)
			golden(t, name, got)
			if !strings.Contains(got, "exit: 2\n") || registerFile(t, root) != before {
				t.Errorf("a refusal exits non-zero and writes nothing: %s", got)
			}
		})
	}
}

func TestSetFourSentenceSummaryWritesAndWarnsNamingTheTerm(t *testing.T) {
	root := rootCopy(t, "root")
	got := run(t, root, "set", "Template", "summary=One. Two. Three. Four.")
	if !strings.Contains(got, "exit: 0\n") || !strings.Contains(got, "demo.trm.template: summary has 4 sentences") ||
		!strings.Contains(registerFile(t, root), `"summary": "One. Two. Three. Four."`) {
		t.Errorf("the write succeeds and the warning names the term: %s", got)
	}
	env := envelopeOf(t, run(t, root, "set", "Template", "summary=Five. Six. Seven. Eight.", "--json"))
	if w, _ := env["warnings"].([]any); len(w) != 1 || !strings.Contains(w[0].(string), "demo.trm.template") {
		t.Errorf("--json carries the warning: %v", env)
	}
}
