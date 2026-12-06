package okflink

import (
	"os"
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

func TestReadOnlyNormalisesPaths(t *testing.T) {
	l, root := catalogueWith(t, "external = [\"ext\"]\n[published]\npub = \"/src/pub\"\n")
	t.Chdir(filepath.Dir(root))
	rel := filepath.Base(root)
	// an absolute path with a layout opened from a relative root, and a relative path
	rl, err := Open(rel)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(root, "pub", "a.md"), filepath.Join(rel, "pub", "a.md"), filepath.Join(rel, "own", "..", "pub", "a.md")} {
		if _, ro := rl.ReadOnly(p); !ro {
			t.Errorf("ReadOnly(%s) = false", p)
		}
	}
	if _, ro := l.ReadOnly(filepath.Join(rel, "own", "a.md")); ro {
		t.Error("own is read-only")
	}
}

// A symbolic link inside a writable bundle that points into a read-only one is read-only, and so is
// a path below a bundle root that is itself a symbolic link.
func TestReadOnlyFollowsSymlinks(t *testing.T) {
	l, root := catalogueWith(t, "external = [\"ext\"]\n[published]\npub = \"/src/pub\"\n")
	if err := os.Symlink("../pub", filepath.Join(root, "own", "lnk")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"own/lnk", "own/lnk/a.md", "own/lnk/new/x.md"} {
		if r, ro := l.ReadOnly(filepath.Join(root, p)); !ro || r.Bundle != "pub" {
			t.Errorf("ReadOnly(%s) = %+v, %v", p, r, ro)
		}
	}
	// an external bundle that is a symlink to a directory elsewhere; other is resolved, so the
	// direct path into the target is already real on every OS (macOS /var is a symlink)
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(other, "a.md"), "x")
	root2 := t.TempDir()
	write(t, filepath.Join(root2, ".okf.toml"), "external = [\"ext\"]\n")
	if err := os.Symlink(other, filepath.Join(root2, "ext")); err != nil {
		t.Fatal(err)
	}
	l2, err := Open(root2)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(root2, "ext", "a.md"), filepath.Join(other, "a.md")} {
		if _, ro := l2.ReadOnly(p); !ro {
			t.Errorf("ReadOnly(%s) = false", p)
		}
	}
}

func TestBundleRootOf(t *testing.T) {
	cat := t.TempDir()
	write(t, filepath.Join(cat, ".okf.toml"), "")
	single := t.TempDir()
	for _, tc := range []struct{ root, dir, want string }{
		{cat, filepath.Join(cat, "b", "sub", "deep"), filepath.Join(cat, "b")},
		{cat, filepath.Join(cat, "_archive", "x", "sub"), filepath.Join(cat, "_archive", "x")},
		{cat, cat, cat},
		{cat, filepath.Dir(cat), filepath.Dir(cat)},
		{single, filepath.Join(single, "a", "b"), single},
	} {
		if got := BundleRootOf(tc.root, tc.dir); got != tc.want {
			t.Errorf("BundleRootOf(%s, %s) = %s, want %s", tc.root, tc.dir, got, tc.want)
		}
	}
}

// The mount is the source of its published copy: it is authored in the mounted directory, so it is
// not read-only there; the copies of the other bundles stay read-only.
func TestOpenMountedSourceIsNotReadOnly(t *testing.T) {
	_, root := catalogueWith(t, "external = [\"ext\"]\n[published]\npub = \"/src/pub\"\nown = \"/src/own\"\n")
	source := t.TempDir()
	write(t, filepath.Join(source, "a.md"), "x")
	l, err := OpenMounted(source, root, "pub")
	if err != nil {
		t.Fatal(err)
	}
	if r, ro := l.ReadOnly(filepath.Join(source, "a.md")); ro {
		t.Errorf("the mounted source is read-only: %+v", r)
	}
	want := ReadOnlyReason{"own", "/src/own"}
	if r, ro := l.ReadOnly(filepath.Join(root, "own", "a.md")); !ro || r != want {
		t.Errorf("another published copy: %+v, %v; want %+v", r, ro, want)
	}
	if _, ro := l.ReadOnly(filepath.Join(root, "ext", "a.md")); !ro {
		t.Error("an external bundle lost its guard")
	}
}
