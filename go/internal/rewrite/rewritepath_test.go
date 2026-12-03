package rewrite

import (
	"os"
	"path/filepath"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okflink"
)

func layoutOf(t *testing.T, root string) *okflink.Layout {
	t.Helper()
	l, err := okflink.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// A symbolic link below the scan root is not followed: its target may lie anywhere.
func TestRewritePathSkipsSymbolicLinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.md")
	for p, text := range map[string]string{
		filepath.Join(root, "a.md"): "see docs/old.md\n",
		outside:                     "see docs/old.md\n",
	} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.md")); err != nil {
		t.Fatal(err)
	}
	touched, _, _, err := RewritePath(layoutOf(t, root), root, "docs/old.md", "docs/new.md")
	if err != nil || touched != 1 {
		t.Fatalf("touched %d, err %v; want 1", touched, err)
	}
	if got, _ := os.ReadFile(outside); string(got) != "see docs/old.md\n" {
		t.Errorf("the link target was rewritten: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "a.md")); string(got) != "see docs/new.md\n" {
		t.Errorf("a.md = %q", got)
	}
}

// A plain mention in a published bundle is not rewritten; the run counts the file and goes on.
func TestRewritePathLeavesPublishedBundlesAlone(t *testing.T) {
	root := t.TempDir()
	for p, text := range map[string]string{
		".okf.toml":     "[published]\npub = \"/src/pub\"\n",
		"pub/index.md":  "see docs/x.md\n",
		"own/index.md":  "see docs/x.md\n",
		"pub/plain.txt": "docs/x.md\n",
	} {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	touched, _, readOnly, err := RewritePath(layoutOf(t, root), root, "docs/x.md", "docs/y.md")
	if err != nil || touched != 1 {
		t.Fatalf("touched %d, err %v; want 1", touched, err)
	}
	for p, want := range map[string]string{"pub/index.md": "see docs/x.md\n", "pub/plain.txt": "docs/x.md\n", "own/index.md": "see docs/y.md\n"} {
		if got, _ := os.ReadFile(filepath.Join(root, p)); string(got) != want {
			t.Errorf("%s = %q, want %q", p, got, want)
		}
	}
	if len(readOnly) != 1 || readOnly[0].Reason.Bundle != "pub" || readOnly[0].N != 2 {
		t.Errorf("read-only count = %+v, want 2 files of pub", readOnly)
	}
}
