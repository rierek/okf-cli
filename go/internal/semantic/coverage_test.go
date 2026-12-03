package semantic

import (
	"os"
	"path/filepath"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/sqlstore"
	"nas/volume1/data/git/okf-tools/go/internal/tagvec"
)

// A root that is one bundle counts its concepts by the ids the store plans them under: with a
// store that holds no embedding of them, none is covered.
func TestCoverageOfSingleBundleCountsItsConcepts(t *testing.T) {
	root := filepath.Join(t.TempDir(), "acme_retail")
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "check", "testdata", "okf-examples", "acme_retail"))); err != nil {
		t.Fatal(err)
	}
	foreign := []tagvec.ConceptRow{{Key: "k", Path: "elsewhere/x", Model: "m", Dim: 1, Vec: []byte{0}}}
	if err := tagvec.WriteConceptRows(sqlstore.TagvecPath(root), foreign); err != nil {
		t.Fatal(err)
	}
	cov, ok, err := Coverage(root)
	if err != nil || !ok {
		t.Fatalf("Coverage = %v, %v, %v", cov, ok, err)
	}
	if want := (tagvec.Coverage{Embedded: 0, Total: 9}); cov != want {
		t.Errorf("Coverage = %+v; want %+v", cov, want)
	}
}
