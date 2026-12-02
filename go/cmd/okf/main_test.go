package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// okf runs the binary's run() against a root and returns its exit code and stdout.
func okf(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	code := run(append([]string{"--root", root}, args...))
	return code, out.String()
}

func asOfRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range map[string]string{
		".okf.toml":  "",
		"b/index.md": "---\ndescription: d\n---\n# B\n\nIntro.\n",
		"b/a.md":     "---\ntype: Note\nstale_after: '2026-06-01'\n---\nfindable body\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// --as-of pins the clock of every command: staleness in list and find, the `at` of verify.
func TestAsOfPinsTheClock(t *testing.T) {
	root := asOfRoot(t)
	for asOf, stale := range map[string]string{"2026-01-01": `"staleness": "fresh"`, "2026-07-01": `"staleness": "stale"`, "2026-06-01T00:00:00Z": `"staleness": "stale"`} {
		for _, args := range [][]string{{"list", "--where", "type = Note", "--json"}, {"find", "findable", "--json"}} {
			code, out := okf(t, root, append([]string{"--as-of", asOf}, args...)...)
			if code != 0 || !strings.Contains(out, stale) {
				t.Errorf("--as-of %s %v: exit %d, want %s in\n%s", asOf, args, code, stale, out)
			}
		}
	}
	if code, _ := okf(t, root, "--as-of", "2026-12-01", "verify", "--by", "human:x", "b/a"); code != 0 {
		t.Fatalf("verify exit %d", code)
	}
	written, _ := os.ReadFile(filepath.Join(root, "b", "a.md"))
	if !strings.Contains(string(written), "at: 2026-12-01T00:00:00Z") {
		t.Errorf("verify did not write the pinned instant:\n%s", written)
	}
}
