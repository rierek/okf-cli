package navigation_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// list runs `okf list --where <expr>` against the root and returns what it printed.
func list(t *testing.T, root, where string) string {
	t.Helper()
	parsed, err := testApp().Parse([]string{"list", "--where", where})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	if _, err := parsed.Handler(root, parsed.Args); err != nil {
		t.Fatalf("list: %v", err)
	}
	return out.String()
}

// §3.2: a README.md is a concept only with a `type`; without one okf list does not show it.
func TestListShowsReadmeOnlyWithType(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"b/index.md":       "---\ndescription: d\n---\n",
		"b/README.md":      "---\ndescription: findme\n---\n# Readme\n",
		"b/sub/README.md":  "---\ntype: Runbook\ndescription: findme\n---\n# Runbook readme\n",
		"b/note.md":        "---\ntype: Note\ndescription: findme\n---\n",
		"b/number-type.md": "---\ntype: 2026\ndescription: findme\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := list(t, root, "description = findme")
	for path, want := range map[string]bool{
		"b/README": false, "b/number-type": false, "b/sub/README": true, "b/note": true,
	} {
		if has := bytes.Contains([]byte(got), []byte("path: "+path+"\n")); has != want {
			t.Errorf("%s listed = %v, want %v\n%s", path, has, want, got)
		}
	}
}
