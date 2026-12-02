package indexwrite_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// In a root that is one bundle, a link between two subdirectories stays in the index.
func TestReindexSingleBundleKeepsLinksBetweenSubdirs(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"index.md":   "---\nokf_version: \"0.3\"\n---\n# Hull\n",
		"a/x.md":     "---\ntype: Note\ntitle: X\ndescription: d\n---\n",
		"b/index.md": "---\ndescription: s\n---\n# B\n\n<!-- okf:index -->\n<!-- /okf:index -->\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../a/x.md", filepath.Join(root, "b", "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := reindex(t, root, "b"); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, root, "b/index.md"); !strings.Contains(got, "link") {
		t.Errorf("the link is not in the index:\n%s", got)
	}
}
