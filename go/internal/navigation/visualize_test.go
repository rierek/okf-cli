package navigation

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okflink"
)

// graph is the edges "source>target" of bundle name of the catalogue the files make.
func graph(t *testing.T, files map[string]string, name string) []string {
	t.Helper()
	root := t.TempDir()
	files[".okf.toml"] = ""
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	layout, err := okflink.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := findBundle(root, layout.Bundles(), name)
	if err != nil {
		t.Fatal(err)
	}
	_, edges, err := bundleGraph(layout, *b)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range edges {
		src, _ := e.Get("source")
		dst, _ := e.Get("target")
		out = append(out, src.(string)+">"+dst.(string))
	}
	return out
}

const note = "---\ntype: Note\n---\n"

// Edges are the §6-resolved in-bundle links: `../` links, rooted links of a 0.3 bundle, the legacy
// `/<bundle>/…` form of a 0.2 bundle; links in code, a comment, a fence and a sync span are none.
func TestVisualizeEdgesFromResolvedLinks(t *testing.T) {
	files := map[string]string{
		"old/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"old/a.md": note + "[legacy](/old/dir/x.md) [rel](dir/x.md#h) [gone](missing.md) [web](https://x.org/b.md) [out](../cur/p.md)\n" +
			"`[code](b.md)` <!-- [c](b.md) -->\n```\n[f](b.md)\n```\n" +
			"<!-- okf:sync id=blk source=/old/b.md hash=0123456789ab -->\n[s](b.md)\n<!-- /okf:sync -->\n",
		"old/dir/x.md": note + "[up](../b.md)\n",
		"old/b.md":     note + "x\n",
		"cur/index.md": "---\nokf_version: \"0.3\"\n---\n",
		"cur/p.md":     note + "[rooted](/dir/q.md)\n",
		"cur/dir/q.md": note + "x\n",
		"cur/dir/r.md": note + "[up](../p.md) [self](r.md)\n",
	}
	if got, want := graph(t, files, "old"), []string{"a>dir/x", "a>dir/x", "dir/x>b"}; !slices.Equal(got, want) {
		t.Errorf("old edges = %v, want %v", got, want)
	}
	if got, want := graph(t, files, "cur"), []string{"dir/r>p", "p>dir/q"}; !slices.Equal(got, want) {
		t.Errorf("cur edges = %v, want %v", got, want)
	}
}

// A path field that names a concept of the bundle is an edge (§6.4).
func TestVisualizeEdgesFromPathFields(t *testing.T) {
	files := map[string]string{
		"cur/index.md": "---\nokf_version: \"0.3\"\n---\n",
		"cur/p.md":     "---\ntype: Note\nsuperseded_by: /dir/q.md\nsources:\n  - resource: dir/r.md\n  - resource: gone.md\n---\nx\n",
		"cur/dir/q.md": note + "x\n",
		"cur/dir/r.md": note + "x\n",
	}
	if got, want := graph(t, files, "cur"), []string{"p>dir/q", "p>dir/r"}; !slices.Equal(got, want) {
		t.Errorf("edges = %v, want %v", got, want)
	}
}
