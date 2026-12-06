package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A hierarchy cycle that already exists is reported by validate data and blocks no write: add
// writes a term beside the cycle and a term below it, and validate data still reports the one cycle.
func TestAddWorksOverAnExistingHierarchyCycle(t *testing.T) {
	root := rootCopy(t, "root-validate-clean")
	register := `{"id":"0a01","handle":"demo.trm.alpha","kind":"term","name":"Alpha","summary":"A.","status":"draft","parents":["0a02"]}
{"id":"0a02","handle":"demo.trm.beta","kind":"term","name":"Beta","summary":"B.","status":"draft","parents":["0a01"]}
`
	if err := os.WriteFile(filepath.Join(root, "b", "register.jsonl"), []byte(register), 0o644); err != nil {
		t.Fatal(err)
	}
	const cycle = "error: term demo.trm.alpha (b/register.jsonl, line 1) is part of a loop of parent links: demo.trm.alpha -> demo.trm.beta -> demo.trm.alpha\n"
	if out := run(t, root, "validate", "data"); !strings.Contains(out, "exit: 4\n") || !strings.Contains(out, cycle) {
		t.Fatalf("validate data must report the cycle: %s", out)
	}
	for _, args := range [][]string{
		{"add", "--name", "Gamma", "--summary", "C."},
		{"add", "--name", "Delta", "--summary", "D.", "--parent", "demo.trm.alpha"},
	} {
		if out := run(t, root, args...); !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "added demo.trm.") {
			t.Fatalf("%v over a cycle must write: %s", args, out)
		}
	}
	if got := strings.Count(registerFile(t, root), "\n"); got != 4 {
		t.Errorf("register has %d lines, want 4", got)
	}
	// add sorts the register by id and the new ids are random, so the cycle's line may move
	const loop = "is part of a loop of parent links: demo.trm.alpha -> demo.trm.beta -> demo.trm.alpha\n"
	out := run(t, root, "validate", "data")
	if !strings.Contains(out, loop) || !strings.Contains(out, "validate data: 1 error, 0 warnings\n") {
		t.Errorf("after the writes validate data must report only the old cycle: %s", out)
	}
}
