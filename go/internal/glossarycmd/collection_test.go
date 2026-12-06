package glossarycmd_test

import (
	"regexp"
	"strings"
	"testing"
)

func TestAddCollectionThenShowListsItAtTheMemberAndItsDescendants(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	out := run(t, root, "add", "--collection", "--name", "Wiring", "--summary", "How it hangs together.", "--member", "Template",
		"--form", "table", "--names-lang", "de", "--description", "Long.")
	if !regexp.MustCompile(`added demo\.col\.wiring#[0-9a-f]{4}  collection\n`).MatchString(out) || !strings.Contains(out, "exit: 0\n") {
		t.Fatalf("handle and ID must print: %s", out)
	}
	after := registerFile(t, root)
	for _, line := range strings.Split(strings.TrimSuffix(before, "\n"), "\n") {
		if !strings.Contains(after, line+"\n") {
			t.Errorf("the line of the register changed: %s", line)
		}
	}
	if show := run(t, root, "show", "Schablone"); !strings.Contains(show, "  collection: demo.col.wiring\n") {
		t.Errorf("show lists the collection at the member term: %s", show)
	}
	if show := run(t, root, "show", "demo.col.wiring"); !strings.Contains(show, "presentation: table, names in de") || !strings.Contains(show, "member:       demo.trm.template") {
		t.Errorf("show of the collection: %s", show)
	}
}

func TestAssignAndUnassignRoundTrip(t *testing.T) {
	root := rootCopy(t, "root")
	run(t, root, "add", "--collection", "--name", "Wiring", "--summary", "S.")
	start := registerFile(t, root)

	dry := run(t, root, "assign", "Wiring", "Root", "--dry-run")
	if registerFile(t, root) != start || !strings.Contains(dry, "  joins: demo.trm.root\n") || !strings.Contains(dry, "  joins: demo.trm.okf-toml\n") {
		t.Errorf("dry run lists the term and its descendant, writes nothing: %s", dry)
	}
	if out := run(t, root, "assign", "Wiring", "Root"); !strings.Contains(out, "exit: 0\n") || registerFile(t, root) == start {
		t.Fatalf("assign writes: %s", out)
	}
	if show := run(t, root, "show", "demo.trm.okf-toml"); !strings.Contains(show, "  collection: demo.col.wiring\n") {
		t.Errorf("the descendant lists the collection: %s", show)
	}
	assigned := registerFile(t, root)
	if dry := run(t, root, "unassign", "Wiring", "Root", "--dry-run"); registerFile(t, root) != assigned || !strings.Contains(dry, "  leaves: demo.trm.root\n") || !strings.Contains(dry, "  leaves: demo.trm.okf-toml\n") {
		t.Errorf("dry run lists what leaves, writes nothing: %s", dry)
	}
	if out := run(t, root, "unassign", "Wiring", "Root"); !strings.Contains(out, "exit: 0\n") || registerFile(t, root) != start {
		t.Errorf("unassign takes the assignment out again: %s", out)
	}
}

func TestAssignRefusesACycleOfCollections(t *testing.T) {
	root := rootCopy(t, "root")
	run(t, root, "add", "--collection", "--name", "Outer", "--summary", "S.", "--member", "Template")
	run(t, root, "add", "--collection", "--name", "Inner", "--summary", "S.")
	if out := run(t, root, "assign", "Outer", "Inner"); !strings.Contains(out, "exit: 0\n") {
		t.Fatalf("a collection is a member of a collection: %s", out)
	}
	before := registerFile(t, root)
	out := run(t, root, "assign", "Inner", "Outer")
	if strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "a cycle of collections") || registerFile(t, root) != before {
		t.Errorf("a cycle exits non-zero and writes nothing: %s", out)
	}
}

func TestAssignJSONPrintsThePlan(t *testing.T) {
	root := rootCopy(t, "root")
	for _, verb := range []string{"assign", "unassign"} {
		env := envelopeOf(t, run(t, root, verb, "Configuration", "Template", "--dry-run", "--json"))
		plan, _ := env["data"].(map[string]any)
		if env["ok"] != true || plan["verb"] != verb || plan["applied"] != false || plan["terms"] == nil || len(plan["changes"].([]any)) != 1 {
			t.Errorf("%s --json: %v", verb, env)
		}
		run(t, root, "assign", "Configuration", "Template") // the unassign pass needs the member
	}
}

func TestAddRefusesFlagsOfTheOtherKind(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	for _, args := range [][]string{
		{"add", "--name", "X", "--summary", "S.", "--member", "Root"},
		{"add", "--collection", "--name", "X", "--summary", "S.", "--alias", "Y"},
	} {
		if out := run(t, root, args...); strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "does not apply to") || registerFile(t, root) != before {
			t.Errorf("%v: %s", args, out)
		}
	}
}

func TestMembershipGoldens(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"assign-dry-run", []string{"assign", "demo.col.configuration", "Template", "--dry-run"}},
		{"unassign-dry-run", []string{"unassign", "demo.col.configuration", "Root", "--dry-run"}},
		{"assign-refused-json", []string{"assign", "Configuration", "Root", "--json"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			golden(t, c.name, run(t, rootCopy(t, "root"), c.args...))
		})
	}
}

func TestAssignOfAnInheritedTermSaysNothingJoins(t *testing.T) {
	root := rootCopy(t, "root")
	run(t, root, "add", "--collection", "--name", "Wiring", "--summary", "S.", "--member", "Root")
	if out := run(t, root, "assign", "Wiring", "okf.toml", "--dry-run"); !strings.Contains(out, "  no term joins\n") || strings.Contains(out, "joins: ") {
		t.Errorf("a dry run that brings nothing says so: %s", out)
	}
}
