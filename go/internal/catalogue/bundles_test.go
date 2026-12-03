package catalogue_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
)

func write(t *testing.T, root string, files ...string) {
	t.Helper()
	for _, rel := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A root without catalogue marker is one bundle called like its directory; the scopes every
// traversing command shares (list, find, tag verbs, ...) are the same bundle.
func TestMarkerlessRootIsOneBundleEverywhere(t *testing.T) {
	root := filepath.Join(t.TempDir(), "acme")
	write(t, root, "index.md", "metrics/m.md")
	want := []catalogue.BundleDir{{Name: "acme", Root: root}}
	if got, err := catalogue.TopBundles(root); err != nil || !slices.Equal(got, want) {
		t.Errorf("TopBundles = %v, %v; want %v", got, err, want)
	}
	for _, indexable := range []bool{false, true} {
		scopes, err := catalogue.ResolveScopes(root, "", false, indexable)
		if err != nil || !slices.Equal(scopes, []catalogue.Scope{{Bundle: "acme", Path: root}}) {
			t.Errorf("ResolveScopes(indexable=%v) = %v, %v", indexable, scopes, err)
		}
	}
	if got, err := catalogue.ListSearchBundles(root, true); err != nil || !slices.Equal(got, want) {
		t.Errorf("ListSearchBundles = %v, %v", got, err)
	}
}

// With a marker the bundles are the child directories, and `_archive` mirrors stay separate.
func TestMarkedRootListsChildBundles(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".okf.toml", "a/x.md", "b/y.md", "_scratch/z.md", "_archive/c/w.md")
	got, err := catalogue.TopBundles(root)
	if names := catalogue.BundleNames(got); err != nil || !slices.Equal(names, []string{"a", "b"}) {
		t.Errorf("TopBundles = %v, %v", names, err)
	}
	scopes, err := catalogue.ResolveScopes(root, "", true, false)
	var labels []string
	for _, s := range scopes {
		labels = append(labels, s.Bundle)
	}
	if err != nil || !slices.Equal(labels, []string{"a", "b", "_archive/c"}) {
		t.Errorf("ResolveScopes labels = %v, %v", labels, err)
	}
}

// The id prefix of a bundle's concepts: its name under a catalogue marker, none when the root is
// itself the bundle, whether its index carries frontmatter or the root has none (D80).
func TestIDPrefix(t *testing.T) {
	for name, tc := range map[string]struct {
		files []string
		index string // content of the root index.md, written when not empty
		want  string
	}{
		"marker catalogue":            {[]string{".okf.toml", "acme/x.md"}, "", "acme/"},
		"root with index frontmatter": {[]string{"x.md"}, "---\ntype: Bundle\n---\n", ""},
		"root without index":          {[]string{"x.md"}, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "acme")
			write(t, root, tc.files...)
			if tc.index != "" {
				if err := os.WriteFile(filepath.Join(root, "index.md"), []byte(tc.index), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			bundles, err := catalogue.TopBundles(root)
			if err != nil || len(bundles) != 1 {
				t.Fatalf("TopBundles = %v, %v; want one bundle", bundles, err)
			}
			if got := catalogue.IDPrefix(root, bundles[0]); got != tc.want {
				t.Errorf("IDPrefix = %q; want %q", got, tc.want)
			}
		})
	}
}
