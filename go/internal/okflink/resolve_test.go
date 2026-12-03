package okflink

import (
	"os"
	"path/filepath"
	"testing"
)

type want struct {
	kind     Kind
	rel      string // Abs relative to the layout root ("" = not checked)
	exists   bool
	readable bool
	fallback FallbackKind
	suffix   string
	bundle   string
}

func check(t *testing.T, l *Layout, base, src, raw string, form Form, w want) {
	t.Helper()
	got := l.Resolve(filepath.Join(base, src), raw, form)
	rel := ""
	if got.Abs != "" {
		rel, _ = filepath.Rel(base, got.Abs)
		rel = filepath.ToSlash(rel)
	}
	if got.Kind != w.kind || got.Exists != w.exists || got.Readable != w.readable || got.Fallback != w.fallback ||
		got.Suffix != w.suffix || got.Bundle.Name != w.bundle || (w.rel != "" && rel != w.rel) {
		t.Errorf("Resolve(%s, %q, form %d) = {kind %d, abs %q, exists %v, readable %v, fallback %d, suffix %q, bundle %q}\nwant %+v",
			src, raw, form, got.Kind, rel, got.Exists, got.Readable, got.Fallback, got.Suffix, got.Bundle.Name, w)
	}
}

func mini(t *testing.T) (*Layout, string) {
	t.Helper()
	root := abs(t, miniCatalogue)
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return l, root
}

func TestResolveURLAndEmpty(t *testing.T) {
	l, root := mini(t)
	for _, raw := range []string{"https://x.org/a", "HTTP://X", "mailto:a@b.c", "urn:isbn:1", "data:text/plain,a", "//host/x.md", "x-y+z.1:rest"} {
		check(t, l, root, "alpha/links.md", raw, BodyLink, want{kind: URL})
	}
	check(t, l, root, "alpha/links.md", "", BodyLink, want{kind: Empty})
	check(t, l, root, "alpha/links.md", "#top", BodyLink, want{kind: Empty, suffix: "#top"})
	check(t, l, root, "alpha/links.md", "?q=1", BodyLink, want{kind: Empty, suffix: "?q=1"})
}

func TestResolveLegacyBundle(t *testing.T) {
	l, root := mini(t)
	src := "alpha/links.md"
	for _, tc := range []struct {
		raw  string
		want want
	}{
		{"target.md", want{kind: InBundle, rel: "alpha/target.md", exists: true, readable: true, bundle: "alpha"}},
		{"/x.md", want{kind: InBundle, rel: "alpha/x.md", exists: true, readable: true, bundle: "alpha"}},
		{"grüße.md", want{kind: InBundle, rel: "alpha/grüße.md", exists: true, readable: true, bundle: "alpha"}},
		{"my%20note.md", want{kind: InBundle, rel: "alpha/my note.md", exists: true, readable: true, bundle: "alpha"}},
		{"target.md#sec?x", want{kind: InBundle, rel: "alpha/target.md", exists: true, readable: true, bundle: "alpha", suffix: "#sec?x"}},
		{"target.md?x=1#a", want{kind: InBundle, rel: "alpha/target.md", exists: true, readable: true, bundle: "alpha", suffix: "?x=1#a"}},
		{"gone.md", want{kind: InBundle, rel: "alpha/gone.md"}},
		{"100%.md", want{kind: InBundle, rel: "alpha/100%.md"}},
		{"a%2Gb.md", want{kind: InBundle, rel: "alpha/a%2Gb.md"}},
		{"../beta/page.md", want{kind: InCatalogue, rel: "beta/page.md", exists: true, readable: true, bundle: "beta"}},
		{"../_archive", want{kind: InCatalogue, rel: "_archive", exists: true}},
		{"../../outside.md", want{kind: External}},
		// a legacy bundle reads a `/` value as catalogue-absolute when the bundle-root reading misses
		{"/alpha/target.md", want{kind: InBundle, rel: "alpha/target.md", exists: true, readable: true, bundle: "alpha", fallback: LegacyCatalogue}},
		// %2F is decoded before the value is rooted, as validate.py does
		{"%2Fx.md", want{kind: InBundle, rel: "alpha/x.md", exists: true, readable: true, bundle: "alpha"}},
		{"%2Falpha/target.md", want{kind: InBundle, rel: "alpha/target.md", exists: true, readable: true, bundle: "alpha", fallback: LegacyCatalogue}},
		{"/beta/page.md", want{kind: InCatalogue, rel: "beta/page.md", exists: true, readable: true, bundle: "beta", fallback: LegacyCatalogue}},
		{"/TYPES.md", want{kind: InCatalogue, rel: "TYPES.md", exists: true, readable: true, fallback: LegacyCatalogue}},
		{"/beta/gone.md", want{kind: InBundle, rel: "alpha/beta/gone.md"}},
		{"/nobundle/x.md", want{kind: InBundle, rel: "alpha/nobundle/x.md"}},
	} {
		check(t, l, root, src, tc.raw, BodyLink, tc.want)
	}
}

func TestResolveBundleRootFallback(t *testing.T) {
	l, root := mini(t)
	src := "alpha/concepts/legacy.md"
	check(t, l, root, src, "assets/data.csv", PathField,
		want{kind: InBundle, rel: "alpha/assets/data.csv", exists: true, readable: true, bundle: "alpha", fallback: BundleRoot})
	check(t, l, root, src, "assets/data.csv", BodyLink, want{kind: InBundle, rel: "alpha/concepts/assets/data.csv"})
	check(t, l, root, src, "/assets/data.csv", PathField,
		want{kind: InBundle, rel: "alpha/assets/data.csv", exists: true, readable: true, bundle: "alpha"})

	// a bundle that declares 0.3 gets no fallback
	cur := t.TempDir()
	write(t, filepath.Join(cur, "index.md"), "---\nokf_version: \"0.3\"\n---\n")
	write(t, filepath.Join(cur, "c", "x.md"), "x")
	write(t, filepath.Join(cur, "assets", "data.csv"), "x")
	lc, err := Open(cur)
	if err != nil {
		t.Fatal(err)
	}
	check(t, lc, cur, "c/x.md", "assets/data.csv", PathField, want{kind: InBundle, rel: "c/assets/data.csv"})
}

func TestResolveCurrentBundle(t *testing.T) {
	l, root := mini(t)
	src := "beta/page.md"
	for _, tc := range []struct {
		raw  string
		want want
	}{
		{"/page.md", want{kind: InBundle, rel: "beta/page.md", exists: true, readable: true, bundle: "beta"}},
		// no fallback: §6 reads `/` from the bundle root only
		{"/beta/page.md", want{kind: InBundle, rel: "beta/beta/page.md"}},
		{"/alpha/target.md", want{kind: InBundle, rel: "beta/alpha/target.md"}},
		{"/TYPES.md", want{kind: InBundle, rel: "beta/TYPES.md"}},
		{"../alpha/target.md", want{kind: InCatalogue, rel: "alpha/target.md", exists: true, readable: true, bundle: "alpha"}},
		{"../ext/page.md", want{kind: InCatalogue, rel: "ext/page.md", exists: true, readable: true, bundle: "ext"}},
		{"../TYPES.md", want{kind: InCatalogue, rel: "TYPES.md", exists: true, readable: true}},
		{"../nobundle/x.md", want{kind: External}},
	} {
		check(t, l, root, src, tc.raw, BodyLink, tc.want)
	}
}

func TestResolveExternalBundleAndSingleBundle(t *testing.T) {
	l, root := mini(t)
	check(t, l, root, "ext/page.md", "../alpha/target.md", BodyLink, want{kind: External})
	check(t, l, root, "ext/page.md", "../TYPES.md", BodyLink, want{kind: External})
	check(t, l, root, "ext/index.md", "page.md", BodyLink, want{kind: InBundle, rel: "ext/page.md", exists: true, readable: true, bundle: "ext"})
	// a legacy external source gets no catalogue reading either
	ext := t.TempDir()
	write(t, filepath.Join(ext, ".okf.toml"), "external = [\"e\"]\n")
	write(t, filepath.Join(ext, "e", "index.md"), "---\ntitle: t\n---\n")
	write(t, filepath.Join(ext, "e", "a.md"), "x")
	write(t, filepath.Join(ext, "o", "b.md"), "x")
	le, err := Open(ext)
	if err != nil {
		t.Fatal(err)
	}
	check(t, le, ext, "e/a.md", "/o/b.md", BodyLink, want{kind: InBundle, rel: "e/o/b.md"})
	check(t, le, ext, "e/a.md", "../o/b.md", BodyLink, want{kind: External})

	// a bundle inside a code repository: a link out of it is no error and is never read (AM #70)
	acme := abs(t, acmeRetail)
	ls, err := Open(acme)
	if err != nil {
		t.Fatal(err)
	}
	check(t, ls, acme, "index.md", "../../docs/a.md", BodyLink, want{kind: External})
	check(t, ls, acme, "tables/index.md", "../metrics/index.md", BodyLink,
		want{kind: InBundle, rel: "metrics/index.md", exists: true, readable: true, bundle: "acme_retail"})
	// a source outside every bundle
	if got := ls.Resolve(filepath.Join(filepath.Dir(acme), "x.md"), "a.md", BodyLink); got.Kind != External {
		t.Errorf("source outside the layout: %+v", got)
	}
}

func TestResolveNFC(t *testing.T) {
	for _, tc := range []struct{ disk, link string }{
		{"u\u0308.md", "\u00fc.md"},
		{"\u00fc.md", "u\u0308.md"},
	} {
		root := t.TempDir()
		write(t, filepath.Join(root, "index.md"), "---\nokf_version: \"0.3\"\n---\n")
		write(t, filepath.Join(root, "dir\u00fc", tc.disk), "x")
		write(t, filepath.Join(root, "a.md"), "x")
		l, err := Open(root)
		if err != nil {
			t.Fatal(err)
		}
		got := l.Resolve(filepath.Join(root, "a.md"), "dir\u00fc/"+tc.link, BodyLink)
		if !got.Exists || got.Kind != InBundle || !got.Readable {
			t.Fatalf("link %q to file %q: %+v", tc.link, tc.disk, got)
		}
		a, err1 := os.Stat(got.Abs)
		b, err2 := os.Stat(filepath.Join(root, "dir\u00fc", tc.disk))
		if err1 != nil || err2 != nil || !os.SameFile(a, b) {
			t.Errorf("Abs %q is not the file %q", got.Abs, tc.disk)
		}
		// the directory segment is matched too
		got = l.Resolve(filepath.Join(root, "a.md"), "diru\u0308/"+tc.link, BodyLink)
		if !got.Exists {
			t.Errorf("segment match failed: %+v", got)
		}
	}
}

func TestResolveReadable(t *testing.T) {
	outer := t.TempDir()
	root := filepath.Join(outer, "b")
	write(t, filepath.Join(root, "index.md"), "---\nokf_version: \"0.3\"\n---\n")
	write(t, filepath.Join(root, "a.md"), "x")
	write(t, filepath.Join(root, ".hidden", "h.md"), "x")
	write(t, filepath.Join(outer, "outside.md"), "x")
	if err := os.Symlink(filepath.Join(outer, "outside.md"), filepath.Join(root, "leave.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.md", filepath.Join(root, "stay.md")); err != nil {
		t.Fatal(err)
	}
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for raw, w := range map[string]want{
		"a.md":          {kind: InBundle, exists: true, readable: true, bundle: "b"},
		"stay.md":       {kind: InBundle, exists: true, readable: true, bundle: "b"},
		".hidden/h.md":  {kind: InBundle, exists: true, bundle: "b"},
		"leave.md":      {kind: InBundle, exists: true, bundle: "b"},
		"../outside.md": {kind: External},
	} {
		check(t, l, root, "a.md", raw, BodyLink, w)
	}
	// a catalogue-root directory is no readable file
	l2, croot := mini(t)
	check(t, l2, croot, "beta/page.md", "../_archive", BodyLink, want{kind: InCatalogue, exists: true})
}

func TestResolveMounted(t *testing.T) {
	root := abs(t, miniCatalogue)
	for _, version := range []string{"0.2", "0.3"} {
		mount := t.TempDir()
		write(t, filepath.Join(mount, "index.md"), "---\nokf_version: \""+version+"\"\n---\n")
		write(t, filepath.Join(mount, "a.md"), "x")
		write(t, filepath.Join(mount, "sub", "b.md"), "x")
		l, err := OpenMounted(mount, root, "alpha")
		if err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(mount, "sub", "b.md")
		inMount := func(raw string, form Form) Target { return l.Resolve(src, raw, form) }

		if got := inMount("../a.md", BodyLink); got.Kind != InBundle || got.Abs != filepath.Join(mount, "a.md") || !got.Exists || got.Bundle.Name != "alpha" {
			t.Errorf("%s: ../a.md = %+v", version, got)
		}
		// out of the mount and into a sibling bundle, as if the mount lay at <catalogue>/alpha
		if got := inMount("../../beta/page.md", BodyLink); got.Kind != InCatalogue || got.Abs != filepath.Join(root, "beta", "page.md") || !got.Exists {
			t.Errorf("%s: ../../beta/page.md = %+v", version, got)
		}
		// and back into the mounted bundle by its catalogue name
		if got := inMount("../../alpha/a.md", BodyLink); got.Kind != InBundle || got.Abs != filepath.Join(mount, "a.md") || !got.Exists {
			t.Errorf("%s: ../../alpha/a.md = %+v", version, got)
		}
		got := inMount("/alpha/a.md", BodyLink)
		if version == "0.2" {
			if got.Kind != InBundle || got.Abs != filepath.Join(mount, "a.md") || !got.Exists || got.Fallback != LegacyCatalogue || got.Bundle.Name != "alpha" {
				t.Errorf("0.2: /alpha/a.md = %+v", got)
			}
		} else if got.Kind != InBundle || got.Exists || got.Fallback != NoFallback {
			t.Errorf("0.3: /alpha/a.md = %+v", got)
		}
		// another bundle's link to the mounted one resolves into the mount
		beta := l.Resolve(filepath.Join(root, "beta", "page.md"), "../alpha/a.md", BodyLink)
		if beta.Kind != InCatalogue || beta.Abs != filepath.Join(mount, "a.md") || !beta.Exists || beta.Bundle.Name != "alpha" {
			t.Errorf("%s: beta -> alpha = %+v", version, beta)
		}
	}
}

// A symbolic link in the catalogue root exists but is no readable file.
func TestResolveCatalogueRootSymlink(t *testing.T) {
	outer := t.TempDir()
	root := filepath.Join(outer, "cat")
	write(t, filepath.Join(root, ".okf.toml"), "")
	write(t, filepath.Join(root, "b", "index.md"), "---\nokf_version: \"0.3\"\n---\n")
	write(t, filepath.Join(root, "b", "a.md"), "x")
	write(t, filepath.Join(root, "REAL.md"), "x")
	write(t, filepath.Join(outer, "outside.md"), "x")
	if err := os.Symlink(filepath.Join(outer, "outside.md"), filepath.Join(root, "LINK.md")); err != nil {
		t.Fatal(err)
	}
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	check(t, l, root, "b/a.md", "../REAL.md", BodyLink, want{kind: InCatalogue, exists: true, readable: true})
	check(t, l, root, "b/a.md", "../LINK.md", BodyLink, want{kind: InCatalogue, exists: true})
}

// A file directly in the catalogue root reads from the root and finds the bundles; any other file
// outside every bundle finds nothing.
func TestResolveFromCatalogueRootFile(t *testing.T) {
	l, root := mini(t)
	check(t, l, root, "README.md", "alpha/target.md", BodyLink, want{kind: InCatalogue, rel: "alpha/target.md", exists: true, readable: true, bundle: "alpha"})
	check(t, l, root, "README.md", "/beta/page.md", BodyLink, want{kind: InCatalogue, rel: "beta/page.md", exists: true, readable: true, bundle: "beta"})
	check(t, l, root, "README.md", "TYPES.md", BodyLink, want{kind: InCatalogue, rel: "TYPES.md", exists: true, readable: true})
	check(t, l, root, "README.md", "gone/x.md", BodyLink, want{kind: External})
	check(t, l, root, "_stray/x.md", "../alpha/target.md", BodyLink, want{kind: External})
}
