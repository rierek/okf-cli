package glossarycmd_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// removeRegister is the register of a: a term with a child and a collection, and its successor.
const removeRegister = `{"id": "0001", "kind": "term", "name": "Old", "summary": "Goes away.", "status": "approved"}
{"id": "0002", "kind": "term", "name": "Successor", "summary": "Comes instead.", "status": "approved"}
{"id": "0003", "kind": "term", "name": "Child", "summary": "Below Old.", "status": "approved", "parents": ["0001"]}
{"id": "0004", "handle": "a.col.set", "kind": "collection", "name": "Set", "summary": "Holds.", "description": "Holds.", "members": ["0001"], "form": "list"}
`

// tombRegister holds a tombstone and entries that point nowhere near it.
const tombRegister = `{"id": "0001", "kind": "removed"}
{"id": "0002", "kind": "term", "name": "Successor", "summary": "Comes instead.", "status": "approved"}
{"id": "0004", "handle": "a.col.set", "kind": "collection", "name": "Set", "summary": "Holds.", "description": "Holds.", "members": [], "form": "list"}
`

const tombstone = `{"id": "0001", "kind": "removed"}` + "\n"

func readRegister(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "a.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Criteria 1 to 4, 18 and 19: remove refuses with every place until the uses are moved, then
// writes the tombstone; show reports the ID as removed by ID and by handle; the successor takes
// the old name as avoid entry only after the removal.
func TestRemoveRefusesThenLeavesATombstoneThatShowReports(t *testing.T) {
	a, _, _ := refHost(t, removeRegister, nil)
	start := readRegister(t, a)

	out := run(t, a, "remove", "Old")
	if ok(out) || !strings.Contains(out, "exit: 2\n") {
		t.Fatalf("a used entry exits 2:\n%s", out)
	}
	impact := run(t, a, "impact", "Old")
	places := 0
	for _, line := range strings.Split(impact, "\n") {
		if m := regexp.MustCompile(`^(parent|member|block|reference|pointer|enum|enum_from|inherited)\s+(\S+)\s+(\S+)\s+(\S+)`).FindStringSubmatch(line); m != nil {
			places++
			if want := m[1] + "  " + m[2] + "  " + m[3] + "  field " + m[4]; !strings.Contains(out, want) {
				t.Errorf("remove lacks the place impact lists, %q:\n%s", want, out)
			}
		}
	}
	if places != 2 || !strings.Contains(out, "parent  a  a.trm.child#0003  field parents") || !strings.Contains(out, "member  a  a.col.set#0004  field members") {
		t.Errorf("own child and membership are the places (%d):\n%s", places, out)
	}
	if readRegister(t, a) != start {
		t.Error("a refused remove writes nothing")
	}

	if out := run(t, a, "set", "Successor", "avoid=Old"); ok(out) || !strings.Contains(out, "a.trm.old") {
		t.Errorf("before the remove the old term holds the name:\n%s", out)
	}
	for _, args := range [][]string{{"set", "Child", "parents="}, {"unassign", "Set", "Old"}} {
		if out := run(t, a, args...); !ok(out) {
			t.Fatalf("%v:\n%s", args, out)
		}
	}
	moved := readRegister(t, a)
	if out := run(t, a, "remove", "Old", "--dry-run"); !ok(out) || readRegister(t, a) != moved || !strings.Contains(out, "would remove a.trm.old#0001") {
		t.Errorf("a dry run writes nothing:\n%s", out)
	}
	out = run(t, a, "remove", "Old")
	if !ok(out) || !strings.Contains(out, "removed a.trm.old#0001") || !strings.Contains(out, "not checked: ") {
		t.Fatalf("remove:\n%s", out)
	}
	if got := readRegister(t, a); !strings.HasPrefix(got, tombstone) || strings.Contains(got, `"name": "Old"`) {
		t.Errorf("the register holds the tombstone for Old:\n%s", got)
	}
	for _, query := range []string{"0001", "a.trm.old#0001"} {
		if out := run(t, a, "show", query); !strings.Contains(out, "a:0001  removed (tombstone)") || !ok(out) {
			t.Errorf("show %s reports the removal:\n%s", query, out)
		}
	}
	if out := run(t, a, "set", "Successor", "avoid=Old"); !ok(out) {
		t.Errorf("after the remove the successor takes the old name:\n%s", out)
	}
	// Old is now a discouraged name of the successor: remove never follows it
	moved = readRegister(t, a)
	if out := run(t, a, "remove", "Old"); ok(out) || !strings.Contains(out, "discouraged name") || readRegister(t, a) != moved {
		t.Errorf("a discouraged name removes nothing: %s", out)
	}
	if out := run(t, a, "remove", "0001"); ok(out) || !strings.Contains(out, "exit: 3\n") {
		t.Errorf("a removed entry is gone: %s", out)
	}
}

// Criterion 21: no later verb touches the tombstone line, and no verb purges it.
func TestTombstoneStaysForGood(t *testing.T) {
	a, _, _ := refHost(t, tombRegister, nil)
	for _, args := range [][]string{
		{"add", "--name", "Fresh", "--summary", "New."}, {"set", "Successor", "summary=Changed."},
		{"rename", "Successor", "Heir"}, {"assign", "Set", "Heir"}, {"reference", "c.trm.gamma"},
		{"update"}, {"validate"}, {"list"}, {"export"}, {"show", "Heir"},
	} {
		if out := run(t, a, args...); !ok(out) {
			t.Fatalf("%v with a tombstone in the register:\n%s", args, out)
		}
		if !strings.HasPrefix(readRegister(t, a), tombstone) {
			t.Fatalf("%v changed the tombstone line:\n%s", args, readRegister(t, a))
		}
	}
	for _, verb := range []string{"purge", "compact", "prune", "gc", "vacuum", "restore"} {
		if _, err := testApp().Parse([]string{"glossary", verb}); err == nil {
			t.Errorf("glossary %s is a verb: tombstones are kept for good", verb)
		}
	}
	if out := run(t, a, "list"); strings.Contains(out, "0001") {
		t.Errorf("list shows the tombstone as a term:\n%s", out)
	}
	if out := run(t, a, "export", "--json"); strings.Contains(out, `"0001"`) {
		t.Errorf("export shows the tombstone:\n%s", out)
	}
}

// Criterion 20: there is no force flag.
func TestRemoveHasNoForceFlag(t *testing.T) {
	if _, err := testApp().Parse([]string{"glossary", "remove", "Old", "--force"}); err == nil {
		t.Error("--force must be an unknown flag")
	}
}

// Criterion 22: an ID of several registers exits non-zero and lists every hit; nothing is written.
func TestRemoveRefusesAnAmbiguousID(t *testing.T) {
	a, _, _ := refHost(t, impactRegister, nil)
	start := readRegister(t, a)
	out := run(t, a, "remove", "9001")
	if ok(out) || !strings.Contains(out, "exit: 2\n") {
		t.Errorf("an ambiguous ID exits 2:\n%s", out)
	}
	for _, hit := range []string{"a.trm.mine-too#9001", "b.trm.dup#9001", "c.trm.dup-two#9001"} {
		if !strings.Contains(out, hit) {
			t.Errorf("every hit is listed, lacks %s:\n%s", hit, out)
		}
	}
	if readRegister(t, a) != start {
		t.Error("nothing is written")
	}
	if out := run(t, a, "remove", "a.trm.mine-too#9001", "--dry-run"); !ok(out) {
		t.Errorf("a handle names one entry:\n%s", out)
	}
}

// Criterion 23 and the golden of the answers: --json prints the plan with the refusals, their
// places and the impact report in the envelope.
func TestRemoveGoldens(t *testing.T) {
	a, _, _ := refHost(t, removeRegister, nil)
	golden(t, "remove-refused-text", run(t, a, "remove", "Old"))
	golden(t, "remove-refused-json", run(t, a, "remove", "Old", "--json"))
	golden(t, "remove-dry-json", run(t, a, "remove", "Successor", "--dry-run", "--json"))
	golden(t, "remove-dry-text", run(t, a, "remove", "Successor", "--dry-run"))
	env := envelopeOf(t, run(t, a, "remove", "Successor", "--json"))
	data, _ := env["data"].(map[string]any)
	if env["ok"] != true || data["applied"] != true || data["impact"] == nil {
		t.Errorf("the plan is the data of the envelope: %v", env)
	}
	if !strings.Contains(readRegister(t, a), `{"id": "0002", "kind": "removed"}`) {
		t.Errorf("remove --json writes:\n%s", readRegister(t, a))
	}
}

// Criterion 5: a leaf under a member term stays until `set parents=` takes it out of the tree.
func TestRemoveLeafUnderAMemberTermStaysUntilItLeavesTheTree(t *testing.T) {
	a, _, _ := refHost(t, `{"id": "0001", "kind": "term", "name": "Root", "summary": "Top.", "status": "approved"}
{"id": "0002", "kind": "term", "name": "Leaf", "summary": "Below.", "status": "approved", "parents": ["0001"]}
{"id": "0004", "handle": "a.col.set", "kind": "collection", "name": "Set", "summary": "Holds.", "description": "Holds.", "members": ["0001"], "form": "list"}
`, nil)
	if out := run(t, a, "remove", "Leaf"); ok(out) || !strings.Contains(out, "inherited  a  a.col.set#0004  field members  (descendant of a.trm.root#0001)") {
		t.Fatalf("the leaf is shown by the collection:\n%s", out)
	}
	if out := run(t, a, "set", "Leaf", "parents="); !ok(out) {
		t.Fatalf("set:\n%s", out)
	}
	if out := run(t, a, "remove", "Leaf"); !ok(out) {
		t.Errorf("out of the tree the leaf goes:\n%s", out)
	}
}
