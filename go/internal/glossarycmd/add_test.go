package glossarycmd_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func registerFile(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "b", "register.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// envelopeOf is the JSON envelope inside a run record.
func envelopeOf(t *testing.T, record string) map[string]any {
	t.Helper()
	_, out, _ := strings.Cut(record, "--- stdout\n")
	out, _, _ = strings.Cut(out, "--- stderr\n")
	var env map[string]any
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("no envelope in %q: %v", record, err)
	}
	return env
}

func TestAddWritesOneSortedLineAndShowFindsIt(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	out := run(t, root, "add", "--name", "Fähigkeit", "--summary", "What a project can do.", "--alias", "Skill@en")
	m := regexp.MustCompile(`added demo\.trm\.faehigkeit#([0-9a-f]{4})  term  draft\n`).FindStringSubmatch(out)
	if !strings.Contains(out, "exit: 0\n") || m == nil {
		t.Fatalf("handle, ID and status must print: %s", out)
	}
	after := registerFile(t, root)
	oldLines, newLines := strings.Split(strings.TrimSuffix(before, "\n"), "\n"), strings.Split(strings.TrimSuffix(after, "\n"), "\n")
	if len(newLines) != len(oldLines)+1 || !slices.IsSorted(newLines) {
		t.Errorf("one more line, sorted:\n%s", after)
	}
	if show := run(t, root, "show", "Skill"); !strings.Contains(show, "demo.trm.faehigkeit#"+m[1]) {
		t.Errorf("show must find the term by its alias with language: %s", show)
	}
}

func TestAddDryRunWritesNothingAndJSONIsThePlan(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	text := run(t, root, "add", "--name", "Facet", "--summary", "S.", "--dry-run")
	if registerFile(t, root) != before || !strings.Contains(text, "would add demo.trm.facet#") || !strings.Contains(text, "+{\"id\": ") {
		t.Errorf("dry run prints the plan and diff, writes nothing: %s", text)
	}
	env := envelopeOf(t, run(t, root, "add", "--name", "Facet", "--summary", "S.", "--dry-run", "--json"))
	plan := env["data"].(map[string]any)
	changes := plan["changes"].([]any)
	if env["ok"] != true || plan["applied"] != false || len(changes) != 1 || changes[0].(map[string]any)["entry"].(map[string]any)["handle"] != "demo.trm.facet" {
		t.Errorf("--json prints the plan: %v", env)
	}
	if registerFile(t, root) != before {
		t.Error("dry run changed the register")
	}
	env = envelopeOf(t, run(t, root, "add", "--name", "Facet", "--summary", "S.", "--json"))
	if env["data"].(map[string]any)["applied"] != true || registerFile(t, root) == before {
		t.Errorf("a real run applies the plan: %v", env)
	}
}

func TestAddRefusalGoldens(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"add-refused", []string{"add", "--name", "Wurzel", "--alias", "Wurzel@de", "--summary", "S.", "--avoid", "Template"}},
		{"add-refused-json", []string{"add", "--name", "Root", "--summary", "S.", "--json"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := rootCopy(t, "root")
			before := registerFile(t, root)
			got := run(t, root, c.args...)
			golden(t, c.name, got)
			if !strings.Contains(got, "exit: 2\n") || registerFile(t, root) != before {
				t.Errorf("a refusal exits non-zero and writes nothing: %s", got)
			}
		})
	}
}
