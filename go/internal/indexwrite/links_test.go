package indexwrite_test

import (
	"strings"
	"testing"
)

const managed = "<!-- okf:index -->\n<!-- /okf:index -->\n"

// Spec 0.3: managed blocks link relative to the directory of the index file, percent-encoded.
func TestManagedBlocksLinkRelative(t *testing.T) {
	root := initRoot(t, map[string]string{
		"index.md":          "---\nokf_version: \"0.3\"\n---\n# B\n\n" + managed,
		"index-map.md":      "# Map\n\n" + managed,
		"x.md":              "---\ntype: Note\ntitle: X\n---\n",
		"my note.md":        "---\ntype: Note\ntitle: My note\n---\n",
		"sub/index.md":      "# Sub\n\n" + managed,
		"sub/y.md":          "---\ntype: Note\ntitle: Y\n---\n",
		"sub/deep/index.md": "# Deep\n\n" + managed,
		"sub/deep/z.md":     "---\ntype: Note\ntitle: Z\n---\n",
		"süß/index.md":      "# Süß\n\n" + managed,
		"süß/a.md":          "---\ntype: Note\ntitle: A\n---\n",
	})
	if err := reindex(t, root, "b"); err != nil {
		t.Fatal(err)
	}
	index := readIndex(t, root, "b/index.md")
	for _, want := range []string{"* [Sub](sub/index.md)", "* [Süß](süß/index.md)", "* [X](x.md)", "* [My note](my%20note.md)"} {
		if !strings.Contains(index, want) {
			t.Errorf("index.md lacks %q:\n%s", want, index)
		}
	}
	if got := readIndex(t, root, "b/sub/index.md"); !strings.Contains(got, "* [Deep](deep/index.md)") || !strings.Contains(got, "* [Y](y.md)") {
		t.Errorf("sub/index.md:\n%s", got)
	}
	tree := readIndex(t, root, "b/index-map.md")
	for _, want := range []string{"* [Sub](sub/index.md)\n", "  * [Deep](sub/deep/index.md)\n", "    * [Z](sub/deep/z.md)\n", "  * [Y](sub/y.md)\n", "* [My note](my%20note.md)"} {
		if !strings.Contains(tree, want) {
			t.Errorf("index-map.md lacks %q:\n%s", want, tree)
		}
	}
	for _, rel := range []string{"b/index.md", "b/index-map.md", "b/sub/index.md", "b/sub/deep/index.md", "b/süß/index.md"} {
		if got := readIndex(t, root, rel); strings.Contains(got, "](/") {
			t.Errorf("%s holds a link that starts with /:\n%s", rel, got)
		}
	}
}

// A concept named INDEX.md can host a managed block; the block never links its host.
func TestManagedBlockLeavesOutItsHostFile(t *testing.T) {
	root := initRoot(t, map[string]string{
		"INDEX.md":     "---\ntype: Note\ntitle: Host\n---\n# Host\n\n" + managed,
		"x.md":         "---\ntype: Note\ntitle: X\n---\n",
		"adr/INDEX.md": "---\ntype: Note\ntitle: Adr host\n---\n# Adr\n\n" + managed,
		"adr/a.md":     "---\ntype: Note\ntitle: A\n---\n",
	})
	if err := reindex(t, root, "b"); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{"b/INDEX.md": "* [X](x.md)", "b/adr/INDEX.md": "* [A](a.md)"} {
		got := readIndex(t, root, rel)
		if !strings.Contains(got, want) {
			t.Errorf("%s lacks %q:\n%s", rel, want, got)
		}
		if strings.Contains(got, "](INDEX.md)") || strings.Contains(got, "[Host]") || strings.Contains(got, "[Adr host]") {
			t.Errorf("%s lists its own file:\n%s", rel, got)
		}
	}
}

// A subdirectory row links the index file under the name it has on disk, and the tree of an
// index-map.md lists it once: as the row, not again as a concept of the subdirectory.
func TestNestedIndexFileKeepsItsNameAndAppearsOnce(t *testing.T) {
	root := initRoot(t, map[string]string{
		"index.md":     "---\nokf_version: \"0.3\"\n---\n# B\n\n" + managed,
		"index-map.md": "# Map\n\n" + managed,
		"adr/INDEX.md": "---\ntype: Note\ntitle: Adr\n---\n# Adr\n\n" + managed,
		"adr/a.md":     "---\ntype: Note\ntitle: A\n---\n",
	})
	if err := reindex(t, root, "b"); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"b/index.md", "b/index-map.md"} {
		got := readIndex(t, root, rel)
		if !strings.Contains(got, "* [Adr](adr/INDEX.md)") {
			t.Errorf("%s lacks the row with the real file name:\n%s", rel, got)
		}
		if strings.Contains(got, "adr/index.md") || strings.Count(got, "INDEX.md") != 1 {
			t.Errorf("%s names the index file wrongly or twice:\n%s", rel, got)
		}
	}
	if got := readIndex(t, root, "b/index-map.md"); !strings.Contains(got, "  * [A](adr/a.md)") {
		t.Errorf("index-map.md lacks the nested concept:\n%s", got)
	}
}
