package glossarycmd_test

import (
	"strings"
	"testing"
)

// The closing lines of the write verbs: a summary, then the one Next step. A preview points at the
// same command without --dry-run, a write at the check of the register.
func TestWriteVerbsEndWithSummaryAndNext(t *testing.T) {
	stale := openEntrances + "stale\n" + closeBlock
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"add", []string{"add", "--name", "Facet", "--summary", "S."}, "add: 1 added\nNext: okf glossary validate\n--- stderr"},
		{"add-dry", []string{"add", "--name", "Facet", "--summary", "S.", "--dry-run"}, "add: 1 would be added\nNext: okf glossary add --name Facet --summary S.\n--- stderr"},
		{"set", []string{"set", "Root", "summary=Changed."}, "set: 1 changed\nNext: okf glossary validate\n--- stderr"},
		{"remove", []string{"remove", "Template"}, "remove: 1 removed\nNext: okf glossary validate\n--- stderr"},
		{"set-same", []string{"set", "Root", "summary=The catalogue directory a command works on."}, "set: 0 changes, the register already holds these values\n--- stderr"},
	} {
		root := rootCopy(t, "root")
		if out := run(t, root, c.args...); !strings.Contains(out, c.want) {
			t.Errorf("%s: want the tail %q in\n%s", c.name, c.want, out)
		}
	}
	docs := blockRoot(t, map[string]string{"a.md": stale, "b.md": "text\n"})
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"update-dry", []string{"update", "--dry-run"}, "update: 1 would be updated\nNext: okf glossary update\n--- stderr"},
		{"insert-dry", []string{"insert", "b.md", "Entrances", "--dry-run"}, "insert: 1 would be inserted\nNext: okf glossary insert b.md Entrances\n--- stderr"},
		{"insert", []string{"insert", "b.md", "Entrances"}, "insert: 1 inserted\nNext: okf glossary validate\n--- stderr"},
		{"update", []string{"update"}, "update: 1 updated, 1 unchanged\nNext: okf glossary validate\n--- stderr"},
		{"update-again", []string{"update"}, "update: 2 unchanged\n--- stderr"},
	} {
		if out := run(t, docs, c.args...); !strings.Contains(out, c.want) {
			t.Errorf("%s: want the tail %q in\n%s", c.name, c.want, out)
		}
	}
	renamed := renameRoot(t)
	if out := run(t, renamed, "rename", "Capability", "Ability", "--dry-run"); !strings.Contains(out, "rename: 1 would be renamed, ") || !strings.Contains(out, "\nNext: okf glossary rename Capability Ability\n--- stderr") {
		t.Errorf("rename preview:\n%s", out)
	}
	if out := run(t, renamed, "rename", "Capability", "Ability"); !strings.Contains(out, "rename: 1 renamed, ") || !strings.Contains(out, "\nNext: okf glossary validate\n--- stderr") {
		t.Errorf("rename write:\n%s", out)
	}
}

// --json carries the same step as the envelope key next; a verb that changes nothing has none.
func TestWriteVerbsJSONCarryNext(t *testing.T) {
	root := rootCopy(t, "root")
	env := envelopeOf(t, run(t, root, "add", "--name", "Facet", "--summary", "S.", "--dry-run", "--json"))
	if env["next"] != "okf glossary add --name Facet --summary S." {
		t.Errorf("preview next: %v", env["next"])
	}
	if env := envelopeOf(t, run(t, root, "set", "Root", "summary=The catalogue directory a command works on.", "--json")); env["next"] != nil {
		t.Errorf("no change, no next: %v", env["next"])
	}
}

func TestReferenceAndImportEndWithNext(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	if out := run(t, a, "reference", "b.trm.alpha", "--dry-run"); !strings.Contains(out, "reference: 1 would be added\nNext: okf glossary reference b.trm.alpha\n--- stderr") {
		t.Errorf("reference preview:\n%s", out)
	}
	if out := run(t, a, "reference", "b.trm.alpha"); !strings.Contains(out, "reference: 1 added\nNext: okf glossary validate\n--- stderr") {
		t.Errorf("reference write:\n%s", out)
	}
	root := rootCopy(t, "root")
	if out := run(t, root, "import", importFixture("table.md")); !strings.Contains(out, "import: 6 imported, 2 skipped\nNext: okf glossary validate\n--- stderr") {
		t.Errorf("import write:\n%s", out)
	}
}
