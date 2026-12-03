package okflink

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const (
	miniCatalogue = "../testdata/mini-catalogue"
	acmeRetail    = "../check/testdata/okf-examples/acme_retail"
)

func abs(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func names(l *Layout) []string {
	var out []string
	for _, b := range l.Bundles() {
		out = append(out, b.Name)
	}
	return out
}

func bundle(t *testing.T, l *Layout, name string) Bundle {
	t.Helper()
	for _, b := range l.Bundles() {
		if b.Name == name {
			return b
		}
	}
	t.Fatalf("no bundle %q in %v", name, names(l))
	return Bundle{}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOpenCatalogue(t *testing.T) {
	root := abs(t, miniCatalogue)
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if l.Kind() != Catalogue || l.Root() != root {
		t.Errorf("kind %v root %q", l.Kind(), l.Root())
	}
	// _ctx is a bundle directory for catalogue.IsBundleDir; the archive adds _archive/gamma.
	if want := []string{"_archive/gamma", "_ctx", "alpha", "beta", "ext"}; !slices.Equal(names(l), want) {
		t.Errorf("bundles %v, want %v", names(l), want)
	}
	for _, tc := range []struct {
		name, version         string
		declared, legacy, ext bool
	}{
		{"alpha", "0.2", true, true, false},
		{"beta", "0.3", true, false, false},
		{"ext", "0.3", true, false, true},
		{"_archive/gamma", "0.2", true, true, false},
		{"_ctx", "", false, true, false},
	} {
		b := bundle(t, l, tc.name)
		if b.Version != tc.version || b.Declared != tc.declared || b.Legacy != tc.legacy || b.External != tc.ext ||
			b.Root != filepath.Join(root, filepath.FromSlash(tc.name)) {
			t.Errorf("%s = %+v", tc.name, b)
		}
	}
}

func TestOpenSingleBundle(t *testing.T) {
	root := abs(t, acmeRetail)
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	bs := l.Bundles()
	if l.Kind() != SingleBundle || len(bs) != 1 || bs[0].Root != root || bs[0].Name != "acme_retail" ||
		bs[0].Version != "0.3" || bs[0].Legacy {
		t.Errorf("kind %v bundles %+v", l.Kind(), bs)
	}
}

func TestOpenAssumedBundle(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no index":          {"a.md": "text\n"},
		"index without fm":  {"index.md": "# Title\n", "a.md": "text\n"},
		"empty directory":   {},
		"subdirectory only": {"sub/index.md": "---\nokf_version: \"0.3\"\n---\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for p, text := range files {
				write(t, filepath.Join(root, p), text)
			}
			l, err := Open(root)
			if err != nil {
				t.Fatal(err)
			}
			bs := l.Bundles()
			if l.Kind() != AssumedBundle || len(bs) != 1 || bs[0].Root != root || bs[0].Declared || !bs[0].Legacy {
				t.Errorf("kind %v bundles %+v", l.Kind(), bs)
			}
		})
	}
}

func TestOpenMissingRoot(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("a missing root opened")
	}
}

func TestLegacy(t *testing.T) {
	for _, tc := range []struct {
		index  string
		legacy bool
	}{
		{`okf_version: "0.3"`, false},
		{`okf_version: "0.10"`, false},
		{`okf_version: "1.0"`, false},
		{`okf_version: "0.3.1"`, false},
		{`okf_version: "0.2.1"`, true},
		{`okf_version: "0.2.x"`, true},
		{`okf_version: "0.2"`, true},
		{`okf_version: "0.2.0"`, true},
		{`okf_version: "0.1"`, true},
		{`okf_version: 0.2`, true},    // unquoted: declares nothing
		{`okf_version: "v0.3"`, true}, // not numbers
		{`okf_version: ""`, true},
		{`okf_version: "0.+3"`, true},
		{`title: none`, true},
	} {
		root := t.TempDir()
		write(t, filepath.Join(root, "index.md"), "---\n"+tc.index+"\n---\n")
		l, err := Open(root)
		if err != nil {
			t.Fatal(err)
		}
		if got := l.Bundles()[0]; got.Legacy != tc.legacy {
			t.Errorf("%s: Legacy = %v, want %v (%+v)", tc.index, got.Legacy, tc.legacy, got)
		}
	}
}

func TestBundleOf(t *testing.T) {
	root := abs(t, miniCatalogue)
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, bundle string // "" = not found
	}{
		{filepath.Join(root, "alpha", "links.md"), "alpha"},
		{filepath.Join(root, "alpha"), "alpha"},
		{filepath.Join(root, "alpha", "notes", "deep", "missing.md"), "alpha"},
		{filepath.Join(root, "_archive", "gamma", "old.md"), "_archive/gamma"},
		{filepath.Join(root, "ext", "page.md"), "ext"},
		{filepath.Join(root, "alphabet", "x.md"), ""},
		{filepath.Join(root, "TYPES.md"), ""},
		{filepath.Join(root, "_archive", "other.md"), ""},
		{root, ""},
		{filepath.Join(filepath.Dir(root), "outside.md"), ""},
		{string(filepath.Separator), ""},
	} {
		b, ok := l.BundleOf(tc.path)
		if ok != (tc.bundle != "") || b.Name != tc.bundle {
			t.Errorf("BundleOf(%s) = %q, %v; want %q", tc.path, b.Name, ok, tc.bundle)
		}
	}
}

func TestOpenMounted(t *testing.T) {
	root := abs(t, miniCatalogue)
	mount := t.TempDir()
	write(t, filepath.Join(mount, "index.md"), "---\nokf_version: \"0.3\"\n---\n")
	l, err := OpenMounted(mount, root, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if l.Kind() != Catalogue || l.Root() != root {
		t.Errorf("kind %v root %q", l.Kind(), l.Root())
	}
	if want := []string{"_archive/gamma", "_ctx", "alpha", "beta", "ext"}; !slices.Equal(names(l), want) {
		t.Errorf("bundles %v, want %v", names(l), want)
	}
	if a := bundle(t, l, "alpha"); a.Root != mount || a.Version != "0.3" || a.Legacy {
		t.Errorf("alpha = %+v", a)
	}
	if b, ok := l.BundleOf(filepath.Join(mount, "x.md")); !ok || b.Name != "alpha" {
		t.Errorf("BundleOf(mount) = %+v, %v", b, ok)
	}
	if _, ok := l.BundleOf(filepath.Join(root, "alpha", "links.md")); ok {
		t.Error("the replaced root still holds paths")
	}
	if !bundle(t, l, "beta").Declared {
		t.Error("another bundle lost its version")
	}
	ext, err := OpenMounted(mount, root, "ext")
	if err != nil {
		t.Fatal(err)
	}
	if !bundle(t, ext, "ext").External {
		t.Error("a mounted external bundle lost its mark")
	}
	added, err := OpenMounted(mount, root, "new")
	if err != nil {
		t.Fatal(err)
	}
	if b := bundle(t, added, "new"); b.Root != mount {
		t.Errorf("new = %+v", b)
	}
}

func TestRelativeRoots(t *testing.T) {
	root := abs(t, miniCatalogue)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	l, err := Open(miniCatalogue)
	if err != nil {
		t.Fatal(err)
	}
	if l.Root() != root {
		t.Errorf("Root = %q, want %q", l.Root(), root)
	}
	if b, ok := l.BundleOf(filepath.Join(root, "alpha", "links.md")); !ok || b.Name != "alpha" {
		t.Errorf("BundleOf = %+v, %v", b, ok)
	}
	m, err := OpenMounted("../check/testdata/okf-examples/acme_retail", miniCatalogue, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	mount := filepath.Join(filepath.Dir(wd), "check", "testdata", "okf-examples", "acme_retail")
	if b, ok := m.BundleOf(filepath.Join(mount, "index.md")); !ok || b.Name != "alpha" || b.Root != mount {
		t.Errorf("mounted BundleOf = %+v, %v", b, ok)
	}
}
