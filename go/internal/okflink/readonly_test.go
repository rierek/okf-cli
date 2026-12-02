package okflink

import (
	"path/filepath"
	"testing"
)

func catalogueWith(t *testing.T, config string) (*Layout, string) {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".okf.toml"), config)
	for _, b := range []string{"own", "pub", "ext", "_archive/old"} {
		write(t, filepath.Join(root, b, "a.md"), "x")
	}
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return l, root
}

func TestReadOnly(t *testing.T) {
	l, root := catalogueWith(t, "external = [\"ext\"]\n[published]\npub = \"/src/pub\"\n\"_archive/old\" = \"/src/old\"\nbad = 3\n")
	for _, tc := range []struct {
		rel  string
		want ReadOnlyReason
		ro   bool
	}{
		{"own/a.md", ReadOnlyReason{}, false},
		{"pub/a.md", ReadOnlyReason{"pub", "/src/pub"}, true},
		{"pub/deep/new.md", ReadOnlyReason{"pub", "/src/pub"}, true},
		{"ext/a.md", ReadOnlyReason{Bundle: "ext"}, true},
		{"_archive/old/a.md", ReadOnlyReason{"_archive/old", "/src/old"}, true},
		{"TYPES.md", ReadOnlyReason{}, false},
	} {
		got, ro := l.ReadOnly(filepath.Join(root, tc.rel))
		if ro != tc.ro || got != tc.want {
			t.Errorf("ReadOnly(%s) = %+v, %v; want %+v, %v", tc.rel, got, ro, tc.want, tc.ro)
		}
	}
	if s := (ReadOnlyReason{"pub", "/src/pub"}).String(); s != "published copy of /src/pub" {
		t.Errorf("String = %q", s)
	}
	if s := (ReadOnlyReason{Bundle: "ext"}).String(); s != "external bundle" {
		t.Errorf("String = %q", s)
	}
}

// An absent or empty [published] table disables the published guard; external still holds.
func TestReadOnlyWithoutPublished(t *testing.T) {
	for _, config := range []string{"external = [\"ext\"]\n", "external = [\"ext\"]\n[published]\n"} {
		l, root := catalogueWith(t, config)
		if _, ro := l.ReadOnly(filepath.Join(root, "pub", "a.md")); ro {
			t.Errorf("%q: pub is read-only", config)
		}
		if _, ro := l.ReadOnly(filepath.Join(root, "ext", "a.md")); !ro {
			t.Errorf("%q: ext is writable", config)
		}
	}
}

// A root that is a bundle itself never refuses.
func TestReadOnlySingleBundle(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "index.md"), "---\nokf_version: \"0.3\"\n---\n")
	write(t, filepath.Join(root, "a.md"), "x")
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ro := l.ReadOnly(filepath.Join(root, "a.md")); ro {
		t.Error("single bundle is read-only")
	}
}
