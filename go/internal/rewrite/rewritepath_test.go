package rewrite

import (
	"os"
	"path/filepath"
	"testing"
)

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
	touched, _, err := RewritePath(root, "docs/old.md", "docs/new.md")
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
