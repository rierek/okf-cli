package linkscan

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okflink"
)

// mkTree writes files (path relative to the returned root, text) into a fresh temporary
// directory and returns that directory.
func mkTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range files {
		ap := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(ap), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ap, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// mkCatalogue is mkTree with a catalogue marker, so the root is read as a catalogue (D80).
func mkCatalogue(t *testing.T, files map[string]string) string {
	t.Helper()
	files[".okf.toml"] = ""
	return mkTree(t, files)
}

func layoutOf(t *testing.T, root string) *okflink.Layout {
	t.Helper()
	l, err := okflink.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestBuildRefMatrix(t *testing.T) {
	for _, tc := range []struct {
		name   string
		files  map[string]string
		target string
		want   []Ref
	}{
		{"same directory and subdirectory",
			map[string]string{
				"docs/arch.md": "# Arch\n", "docs/overview.md": "see [arch](arch.md)\n",
				"README.md": "see [arch](docs/arch.md)\n"},
			"docs/arch.md", []Ref{{"README.md", "docs/arch.md", ""}, {"docs/overview.md", "arch.md", ""}}},
		{"a legacy bundle reads a leading slash from the catalogue root, one bundle",
			map[string]string{"docs/arch.md": "# Arch\n", "docs/x.md": "see [a](/docs/arch.md)\n"},
			"docs/arch.md", []Ref{{"docs/x.md", "/docs/arch.md", ""}}},
		{"a legacy bundle reads a leading slash from the catalogue root",
			map[string]string{"b1/x.md": "# X\n", "b1/foo.md": "[x](/b1/x.md)\n", "b2/bar.md": "[x](/b1/x.md)\n"},
			"b1/x.md", []Ref{{"b1/foo.md", "/b1/x.md", ""}, {"b2/bar.md", "/b1/x.md", ""}}},
		{"URL, mailto and fenced link are ignored, an anchor link counts",
			map[string]string{
				"docs/arch.md": "# Arch\n",
				"docs/x.md": "[ext](https://arch.md)\n[mail](mailto:arch.md)\n[frag](arch.md#top)\n" +
					"```\n[fenced](arch.md)\n```\n"},
			"docs/arch.md", []Ref{{"docs/x.md", "arch.md#top", ""}}},
		{".git and node_modules are pruned",
			map[string]string{
				"docs/arch.md": "# Arch\n", ".git/x.md": "[a](../docs/arch.md)\n",
				"node_modules/y.md": "[a](../docs/arch.md)\n", "docs/.git/z.md": "[a](../arch.md)\n"},
			"docs/arch.md", []Ref{}},
		{"no inbound link", map[string]string{"docs/arch.md": "# Arch\n"}, "docs/arch.md", []Ref{}},
		{"a link in a sync span is the owner's, the live one counts",
			map[string]string{"b/t.md": "# T\n", "b/sync.md": "# S\n\n" + syncBlock + "\n[live](t.md)\n"},
			"b/t.md", []Ref{{"b/sync.md", "t.md", ""}}},
		{"a link that is only a comment, code or an indented block is no reference",
			map[string]string{
				"b/t.md": "# T\n",
				"b/c.md": "<!-- [a](t.md) -->\n%% [b](t.md) %%\n`[c](t.md)`\n\n    [d](t.md)\n\n```\n[e](t.md)\n```\n"},
			"b/t.md", []Ref{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := mkCatalogue(t, tc.files)
			got, err := BuildRefMatrix(layoutOf(t, root), filepath.Join(root, tc.target))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("BuildRefMatrix = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRefMatrixCaseVariants(t *testing.T) {
	root := mkCatalogue(t, map[string]string{
		"b/same.md":     "# S\n",
		"b/twin.md":     "[x](Same.md) [y](same.md) [z](SAME.md)\n",
		"b/dangling.md": "[g](gone.md)\n",
	})
	// Two names for one inode stand in for a case-insensitive filesystem.
	if err := os.Link(filepath.Join(root, "b/same.md"), filepath.Join(root, "b/Same.md")); err != nil {
		t.Skip("no hard links:", err)
	}
	got, err := BuildRefMatrix(layoutOf(t, root), filepath.Join(root, "b/same.md"))
	want := []Ref{{"b/twin.md", "Same.md", ""}, {"b/twin.md", "same.md", ""}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("BuildRefMatrix = %v, %v; want %v", got, err, want)
	}
	// A near miss of an existing file whose target does not exist fails on the target's stat, as
	// os.path.samefile does; a near miss that dangles on both sides is skipped before it.
	if _, err := BuildRefMatrix(layoutOf(t, root), filepath.Join(root, "b/SAME.md")); err == nil {
		t.Error("a case near miss of a missing target must fail")
	}
	if got, err := BuildRefMatrix(layoutOf(t, root), filepath.Join(root, "b/GONE.md")); err != nil || len(got) != 0 {
		t.Errorf("BuildRefMatrix of a dangling near miss = %v, %v; want nothing", got, err)
	}
}

func TestFileMdLinks(t *testing.T) {
	root := mkCatalogue(t, map[string]string{"b/f.md": "---\ntype: Concept\nrelated: \"[fm](h.md)\"\n---\n" +
		"[live1](a.md)\n`[inline](b.md)` <!-- [comment](c.md) --> %% [percent](d.md) %%\n\n" +
		"```\n[fenced](e.md)\n```\n\n    [indented](f.md)\n\n[live2]( g.md#x )\n" +
		"[ext](https://x.org) [m](mailto:a@b) [t](#top)\n[nested](n<!--c-->.md)\n" +
		"[angle](<h h.md> \"T\") ![img](p.png) [ref]: r.md\n\n[def]: d.md \"T\"\nuse [it][def] and [again][def]\n"})
	got, err := FileMdLinks(layoutOf(t, root), filepath.Join(root, "b/f.md"))
	b := filepath.Join(root, "b")
	// the frontmatter is no body, a definition is a link, a target that touches a masked span is none
	want := []Link{
		{"a.md", filepath.Join(b, "a.md"), okflink.InBundle, false, okflink.NoFallback, ""},
		{"g.md#x", filepath.Join(b, "g.md"), okflink.InBundle, false, okflink.NoFallback, ""},
		{"h h.md", filepath.Join(b, "h h.md"), okflink.InBundle, false, okflink.NoFallback, ""},
		{"p.png", filepath.Join(b, "p.png"), okflink.InBundle, false, okflink.NoFallback, ""},
		{"d.md", filepath.Join(b, "d.md"), okflink.InBundle, false, okflink.NoFallback, ""},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("FileMdLinks = %v, %v; want %v", got, err, want)
	}
}

func TestOutboundLinks(t *testing.T) {
	root := mkCatalogue(t, map[string]string{
		"d/a.md": "[x]( ../e/t.md?q ) [m](mailto:a@b) [g](gone.md#x) [u](https://u.org) [r](/e/t.md) [o](../../outside.md)\n",
		"e/t.md": "t\n"})
	layout := layoutOf(t, root)
	got, err := OutboundLinks(layout, filepath.Join(root, "d/a.md"))
	tgt := filepath.Join(root, "e/t.md")
	want := []Outbound{{"../e/t.md?q", tgt, "", true, false}, {"gone.md#x", filepath.Join(root, "d/gone.md"), "", false, false},
		{"/e/t.md", tgt, "", true, false}, {"../../outside.md", filepath.Join(filepath.Dir(root), "outside.md"), "", false, true}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("OutboundLinks = %v, %v; want %v", got, err, want)
	}
	// The scan and the matrix share one resolution.
	var links []SourceLink
	for l, err := range IterMdLinks(layout) {
		if err != nil {
			t.Fatal(err)
		}
		links = append(links, l)
	}
	if len(links) != 4 || links[0].Source != "d/a.md" || links[0].Raw != "../e/t.md?q" || links[0].Resolved != tgt ||
		links[0].Kind != okflink.InCatalogue || links[3].Kind != okflink.External {
		t.Errorf("IterMdLinks = %v", links)
	}
}

// Spec §6 through the locator: a 0.3 bundle reads `/x.md` from its own root, a legacy bundle falls
// back to the catalogue root, a relative link into a sibling bundle counts, a link out of the
// catalogue is external and never looked up.
func TestBuildRefMatrixThroughTheLocator(t *testing.T) {
	root := mkCatalogue(t, map[string]string{
		"old/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"old/a.md":     "# A\n",
		"old/q.md":     "[legacy](/old/a.md)\n",
		"cur/index.md": "---\nokf_version: \"0.3\"\n---\n",
		"cur/x.md":     "# X\n",
		"cur/p.md": "[root](/x.md) [wrong](/cur/x.md) [sib](../old/a.md) [angle](<x.md> \"T\") [empty text]( x.md ) []( ../old/a.md)\n" +
			"[out](../../docs/z.md)\n",
	})
	layout := layoutOf(t, root)
	for _, tc := range []struct {
		target string
		want   []Ref
	}{
		{"old/a.md", []Ref{{"cur/p.md", "../old/a.md", ""}, {"cur/p.md", "../old/a.md", ""}, {"old/q.md", "/old/a.md", ""}}},
		{"cur/x.md", []Ref{{"cur/p.md", "/x.md", ""}, {"cur/p.md", "x.md", ""}, {"cur/p.md", "x.md", ""}}},
	} {
		got, err := BuildRefMatrix(layout, filepath.Join(root, tc.target))
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("BuildRefMatrix(%s) = %v, %v; want %v", tc.target, got, err, tc.want)
		}
	}
	outs, err := OutboundLinks(layout, filepath.Join(root, "cur/p.md"))
	if err != nil {
		t.Fatal(err)
	}
	last := outs[len(outs)-1]
	if !last.External || last.Exists || last.Raw != "../../docs/z.md" {
		t.Errorf("last outbound = %+v", last)
	}
}

// A root that is one bundle (the spec example): `/` is the bundle root.
func TestBuildRefMatrixSingleBundle(t *testing.T) {
	root := mkTree(t, map[string]string{
		"index.md":             "---\nokf_version: \"0.3\"\n---\n",
		"metrics/gm.md":        "# GM\n",
		"metrics/gm-legacy.md": "[gm](./gm.md)\n",
		"policies/ms.md":       "[gm](/metrics/gm.md)\n",
	})
	got, err := BuildRefMatrix(layoutOf(t, root), filepath.Join(root, "metrics/gm.md"))
	want := []Ref{{"metrics/gm-legacy.md", "./gm.md", ""}, {"policies/ms.md", "/metrics/gm.md", ""}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("BuildRefMatrix = %v, %v; want %v", got, err, want)
	}
}

func TestRefsDisplay(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	for _, tc := range []struct{ p, want string }{
		{filepath.Join(root, "b/x.md"), "b/x.md"},
		{filepath.Join(root, "b/../c/y.md"), "c/y.md"},
		{root, "."},
		{filepath.Join(home, "n/z.md"), "~/n/z.md"},
		{"/etc/hosts", "/etc/hosts"},
		{filepath.Join(root, "../elsewhere.md"), filepath.Join(root, "../elsewhere.md")},
	} {
		if got, err := RefsDisplay(root, tc.p); err != nil || got != tc.want {
			t.Errorf("RefsDisplay(%q) = %q, %v; want %q", tc.p, got, err, tc.want)
		}
	}
}

func TestScanFailures(t *testing.T) {
	root := t.TempDir()
	if _, err := IterRenameScanMd(filepath.Join(root, "missing")); err == nil {
		t.Error("a root that cannot be listed must fail")
	}
	// A dangling link named like a concept is listed as a file and cannot be read.
	if err := os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(root, "bad.md")); err != nil {
		t.Skip("no symlinks:", err)
	}
	if _, err := BuildRefMatrix(layoutOf(t, root), filepath.Join(root, "x.md")); err == nil {
		t.Error("an unreadable file must fail the scan")
	}
	if _, err := OutboundLinks(layoutOf(t, root), filepath.Join(root, "bad.md")); err == nil {
		t.Error("an unreadable file must fail OutboundLinks")
	}
}

// A link that leaves an external bundle is neither an inbound link nor looked up, even when its
// lexical target is a file of the catalogue.
func TestExternalBundleLinksAreNotInbound(t *testing.T) {
	root := mkTree(t, map[string]string{
		".okf.toml":   "external = [\"ext\"]\n",
		"own/a.md":    "# A\n",
		"own/b.md":    "[a](a.md)\n",
		"cat/c.md":    "[a](../own/a.md)\n",
		"ext/page.md": "[a](../own/a.md) [r](/own/a.md)\n",
	})
	layout := layoutOf(t, root)
	got, err := BuildRefMatrix(layout, filepath.Join(root, "own/a.md"))
	want := []Ref{{"cat/c.md", "../own/a.md", ""}, {"own/b.md", "a.md", ""}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("BuildRefMatrix = %v, %v; want %v", got, err, want)
	}
	outs, err := OutboundLinks(layout, filepath.Join(root, "ext/page.md"))
	if err != nil || len(outs) != 2 || !outs[0].External || outs[0].Exists {
		t.Errorf("OutboundLinks = %+v, %v", outs, err)
	}
}
