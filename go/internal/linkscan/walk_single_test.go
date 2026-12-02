package linkscan

import (
	"path/filepath"
	"slices"
	"testing"
)

// A root without marker is one bundle: the rename scan visits each of its files once.
func TestIterRenameScanMdSingleBundle(t *testing.T) {
	root := mkTree(t, map[string]string{"index.md": "x", "metrics/m.md": "x"})
	seq, err := IterRenameScanMd(root)
	if err != nil {
		t.Fatal(err)
	}
	got := slices.Collect(seq)
	want := []string{filepath.Join(root, "index.md"), filepath.Join(root, "metrics/m.md")}
	if !slices.Equal(got, want) {
		t.Errorf("IterRenameScanMd = %v, want %v", got, want)
	}
}
