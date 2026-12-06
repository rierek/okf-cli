package indexwrite_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An uncovered index.md: --check names `--init` as the next step only when --init converts at least
// one of them; an index with no list is skipped by --init, so the step would change nothing.
func TestReindexCheckNamesInitForUncoveredDirectories(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"b/index.md": "---\nokf_version: \"0.3\"\n---\n# b\n",
		"b/note.md":  "---\ntype: Note\ntitle: Note\ndescription: d\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := reindexOut(t, root, "b", "--check")
	want := "Status     Path\nuncovered  b/index.md\nreindex: 0 stale, 1 uncovered, 1 without markers\n"
	if out != want {
		t.Errorf("--check on an index --init skips: got %q, want %q", out, want)
	}
	// with a flat list the index can be converted: the preview of --init says what it would convert
	// and names the run that writes it
	flat := "---\nokf_version: \"0.3\"\n---\n# b\n\n## Contents\n\n- [Note](note.md)\n"
	if err := os.WriteFile(filepath.Join(root, "b/index.md"), []byte(flat), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ = reindexOut(t, root, "b", "--check")
	want = "reindex: 0 stale, 1 uncovered, 1 without markers\nNext: okf reindex b --init\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("--check lacks %q:\n%s", want, out)
	}
	out, _ = reindexOut(t, root, "b", "--init", "--check")
	want = "init: 1 would be converted, 0 skipped\nNext: okf reindex b --init\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("--init --check lacks %q:\n%s", want, out)
	}
}
