package navigation

import (
	"os"
	"path/filepath"
	"testing"
)

// follow does not walk a link that leaves an external bundle, in either direction.
func TestFollowSkipsExternalBundleLinks(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		".okf.toml":   "external = [\"ext\"]\n",
		"own/a.md":    "[b](b.md)\n",
		"own/b.md":    "# B\n",
		"ext/page.md": "[a](../own/a.md)\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	nodes, err := followNodes(root, filepath.Join(root, "own/a.md"), 2, true)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range nodes {
		rel, _ := filepath.Rel(root, n.path)
		got = append(got, rel)
	}
	if len(got) != 2 || got[0] != "own/a.md" || got[1] != "own/b.md" {
		t.Errorf("followed %v, want own/a.md and own/b.md only", got)
	}
}
