package find

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/fts"
	"nas/volume1/data/git/okf-tools/go/internal/sqlstore"
)

// singleBundle copies the acme_retail example, a directory without catalogue marker: D80 reads it
// as one bundle.
func singleBundle(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "acme_retail")
	src := filepath.Join("..", "check", "testdata", "okf-examples", "acme_retail")
	if err := os.CopyFS(root, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	return root
}

func paths(t *testing.T, root string) []string {
	t.Helper()
	r, err := Search(root, Options{Query: "margin", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, h := range r.Hits {
		out = append(out, h.Path)
	}
	slices.Sort(out)
	return out
}

// A root that is one bundle lists its hits by bundle-relative id, the id `okf read` resolves, with
// the substring scan and with the FTS index alike.
func TestSingleBundleHitsAgreeWithAndWithoutIndex(t *testing.T) {
	t.Setenv("VOYAGE_API_KEY", "")
	root := singleBundle(t)
	scan := paths(t, root)
	if !slices.Contains(scan, "metrics/gross-margin") {
		t.Fatalf("scan hits = %v; want metrics/gross-margin", scan)
	}
	for _, p := range scan {
		if strings.HasPrefix(p, ".") || strings.HasPrefix(p, "/") {
			t.Errorf("scan hit %q is not a bundle-relative id", p)
		}
	}
	if _, _, err := fts.Build(root, false); err != nil {
		t.Fatal(err)
	}
	if indexed := paths(t, root); !slices.Equal(indexed, scan) {
		t.Fatalf("indexed hits = %v; want the scan's %v", indexed, scan)
	}
}

// An index path that names no file is reported, not dropped without a word.
func TestIndexPathWithoutFileIsReported(t *testing.T) {
	t.Setenv("VOYAGE_API_KEY", "")
	root := singleBundle(t)
	if _, _, err := fts.Build(root, false); err != nil {
		t.Fatal(err)
	}
	db, err := sqlstore.Open(sqlstore.FTSPath(root), sqlstore.Write)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("UPDATE docs SET path = 'ghost/gross-margin' WHERE path = 'metrics/gross-margin'")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	r, err := Search(root, Options{Query: "margin", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(r.Warnings, func(w string) bool { return strings.Contains(w, "ghost/gross-margin") }) {
		t.Errorf("warnings = %v; want one naming ghost/gross-margin", r.Warnings)
	}
}
