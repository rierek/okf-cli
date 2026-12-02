package move_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/commands"
	"nas/volume1/data/git/okf-tools/go/internal/linkscan"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

var testApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	commands.Register(app)
	return app
})

// run is `okf <args>` against the root: what it printed, the data of a --json run, the error.
func run(t *testing.T, root string, args ...string) (string, string, error) {
	t.Helper()
	parsed, err := testApp().Parse(args)
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	data, err := parsed.Handler(root, parsed.Args)
	var raw []byte
	if err == nil && parsed.Args.JSON {
		if raw, err = pyjson.Marshal(data); err != nil {
			t.Fatal(err)
		}
	}
	return out.String(), string(raw), err
}

// rename is `okf rename <args>` against the root: what it printed.
func rename(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, _, err := run(t, root, append([]string{"rename"}, args...)...)
	if err != nil {
		t.Fatalf("rename %v: %v\n%s", args, err, out)
	}
	return out
}

func tree(t *testing.T, marker bool, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if marker {
		files[".okf.toml"] = ""
	}
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// allResolve checks that every markdown link of every file names an existing file, except the links
// whose text contains `missing` (a dangling link must stay as dangling as it was).
func allResolve(t *testing.T, root string) {
	t.Helper()
	layout, err := okflink.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		links, err := linkscan.FileMdLinks(layout, p)
		if err != nil {
			t.Error(err)
		}
		for _, l := range links {
			if l.Kind == okflink.External {
				continue
			}
			if want := !strings.Contains(l.Raw, "missing"); l.Exists != want {
				rel, _ := filepath.Rel(root, p)
				t.Errorf("%s: link %q exists=%v, want %v", rel, l.Raw, l.Exists, want)
			}
		}
		return nil
	})
}

const (
	v02 = "---\nokf_version: \"0.2\"\n---\n"
	v03 = "---\nokf_version: \"0.3\"\n---\n"
	fm  = "---\ntype: Note\n---\n"
)

func matrix(t *testing.T) string {
	return tree(t, true, map[string]string{
		"old/index.md": v02,
		"old/a.md": fm + "[b](b.md) [c](sub/c.md#h) [img](assets/img.png) ![i](assets/img.png) [d](dir/) [miss](missing.md)\n" +
			"[self](a.md) [selfa](a.md#top) [abs](/old/b.md) [angle](<b.md> \"T\") [out](../cur/p.md) [ext](https://x.org/a)\n",
		"old/b.md":           fm + "[a](a.md) [a2](./a.md#x) [rooted](/old/a.md) [t](<a.md> \"Title\") [d](a.md \"T2\") `[code](a.md)`\n\n[id]: a.md \"Def\"\n",
		"old/sub/c.md":       fm + "x\n",
		"old/assets/img.png": "png",
		"old/dir/x.md":       fm + "x\n",
		"cur/index.md":       v03,
		"cur/p.md":           fm + "[a](../old/a.md) [af](../old/a.md?q=1#frag) [r](q/r.md) [rr](/q/r.md)\n",
		"cur/q/r.md":         fm + "[p](../p.md) [pr](/p.md)\n",
	})
}

// A move inside a bundle, into another directory: inbound links keep their form, own links keep their
// target, the destination name is percent-encoded, titles and angle brackets stay.
func TestRenameSameBundleOtherDirectory(t *testing.T) {
	root := matrix(t)
	rename(t, root, "old/a.md", "old/sub/a 2.md", "--apply")
	allResolve(t, root)
	b := read(t, root, "old/b.md")
	for _, want := range []string{"[a](sub/a%202.md)", "[a2](sub/a%202.md#x)", "[rooted](sub/a%202.md)", "[t](<sub/a%202.md> \"Title\")",
		"[d](sub/a%202.md \"T2\")", "`[code](a.md)`", "[id]: sub/a%202.md \"Def\""} {
		if !strings.Contains(b, want) {
			t.Errorf("old/b.md lacks %q:\n%s", want, b)
		}
	}
	if p := read(t, root, "cur/p.md"); !strings.Contains(p, "[a](../old/sub/a%202.md)") || !strings.Contains(p, "[af](../old/sub/a%202.md?q=1#frag)") {
		t.Errorf("cur/p.md:\n%s", p)
	}
	own := read(t, root, "old/sub/a 2.md")
	for _, want := range []string{"[b](../b.md)", "[c](c.md#h)", "[img](../assets/img.png)", "![i](../assets/img.png)", "[d](../dir/)",
		"[miss](../missing.md)", "[self](a%202.md)", "[selfa](a%202.md#top)", "[abs](/old/b.md)", "[angle](<../b.md> \"T\")",
		"[out](../../cur/p.md)", "[ext](https://x.org/a)"} {
		if !strings.Contains(own, want) {
			t.Errorf("moved file lacks %q:\n%s", want, own)
		}
	}
}

// A move into another bundle: a link across bundles is relative, a link back into the old bundle
// from the new one is relative too.
func TestRenameOtherBundle(t *testing.T) {
	root := matrix(t)
	rename(t, root, "old/a.md", "cur/a.md", "--apply")
	allResolve(t, root)
	if b := read(t, root, "old/b.md"); !strings.Contains(b, "[a](../cur/a.md)") || !strings.Contains(b, "[rooted](../cur/a.md)") {
		t.Errorf("old/b.md:\n%s", b)
	}
	if p := read(t, root, "cur/p.md"); !strings.Contains(p, "[a](a.md)") || !strings.Contains(p, "[af](a.md?q=1#frag)") {
		t.Errorf("cur/p.md:\n%s", p)
	}
	own := read(t, root, "cur/a.md")
	for _, want := range []string{"[b](../old/b.md)", "[c](../old/sub/c.md#h)", "[img](../old/assets/img.png)", "[d](../old/dir/)",
		"[abs](../old/b.md)", "[out](../cur/p.md)", "[self](a.md)"} {
		if !strings.Contains(own, want) {
			t.Errorf("moved file lacks %q:\n%s", want, own)
		}
	}
}

// In a 0.3 bundle a rooted link stays rooted, and a link that resolves the same from the new
// location keeps its bytes.
func TestRenameKeepsRootedAndUnchangedLinks(t *testing.T) {
	root := matrix(t)
	rename(t, root, "cur/q/r.md", "cur/q2/r.md", "--apply")
	allResolve(t, root)
	if p := read(t, root, "cur/p.md"); !strings.Contains(p, "[r](q2/r.md)") || !strings.Contains(p, "[rr](/q2/r.md)") {
		t.Errorf("cur/p.md:\n%s", p)
	}
	if own := read(t, root, "cur/q2/r.md"); own != fm+"[p](../p.md) [pr](/p.md)\n" {
		t.Errorf("own links changed although they resolve the same:\n%s", own)
	}
	rename(t, root, "cur/q2/r.md", "cur/r2.md", "--apply")
	allResolve(t, root)
	if own := read(t, root, "cur/r2.md"); own != fm+"[p](p.md) [pr](/p.md)\n" {
		t.Errorf("own links after moving up:\n%s", own)
	}
}

// A root that is one bundle: a top-level concept moves into a directory.
func TestRenameTopLevelInSingleBundle(t *testing.T) {
	root := tree(t, false, map[string]string{
		"index.md":      v03,
		"top.md":        fm + "[m](metrics/m.md) [self](top.md) [i](index.md)\n",
		"metrics/m.md":  fm + "[t](../top.md) [r](/top.md) [x](<../top.md> \"T\")\n",
		"policies/p.md": fm + "[t](/top.md#a)\n",
	})
	rename(t, root, "top.md", "metrics/top.md", "--apply")
	allResolve(t, root)
	if m := read(t, root, "metrics/m.md"); !strings.Contains(m, "[t](top.md)") || !strings.Contains(m, "[r](/metrics/top.md)") ||
		!strings.Contains(m, "[x](<top.md> \"T\")") {
		t.Errorf("metrics/m.md:\n%s", m)
	}
	if p := read(t, root, "policies/p.md"); !strings.Contains(p, "[t](/metrics/top.md#a)") {
		t.Errorf("policies/p.md:\n%s", p)
	}
	if own := read(t, root, "metrics/top.md"); !strings.Contains(own, "[m](m.md)") || !strings.Contains(own, "[self](top.md)") ||
		!strings.Contains(own, "[i](../index.md)") {
		t.Errorf("moved file:\n%s", own)
	}
}

func guardedCatalogue(t *testing.T) string {
	root := tree(t, false, map[string]string{
		".okf.toml":    "external = [\"ext\"]\n[published]\npub = \"/src/pub\"\n",
		"cur/index.md": v03,
		"cur/a.md":     fm + "x\n",
		"cur/n.md":     fm + "[a](a.md) [[a]]\n",
		"pub/index.md": v03,
		"pub/p.md":     fm + "x\n",
		"pub/n.md":     fm + "[a](../cur/a.md) [[a]]\n",
		"ext/index.md": v03,
		"ext/e.md":     fm + "x\n",
		"ext/n.md":     fm + "[a](../cur/a.md) [[a]]\n",
	})
	return root
}

// Source or destination in a published or external bundle: exit 2 naming the bundle, nothing written.
func TestMoveRefusesReadOnlyBundles(t *testing.T) {
	root := guardedCatalogue(t)
	for _, c := range [][]string{
		{"rename", "pub/p.md", "cur/p.md", "--apply"},
		{"rename", "cur/a.md", "pub/a.md", "--apply"},
		{"rename", "ext/e.md", "cur/e.md", "--apply"},
		{"rename", "cur/a.md", "ext/a.md"},
		{"archive", "pub/p", "--apply"},
		{"archive", "ext/e", "--apply"},
	} {
		_, _, err := run(t, root, c...)
		if f := okferr.As(err); err == nil || f.Code() != 2 || !strings.Contains(f.Message, "refusing to write into") {
			t.Errorf("%v: %v", c, err)
		}
	}
	for _, rel := range []string{"pub/p.md", "ext/e.md", "cur/a.md"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("%s was moved: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "_archive")); err == nil {
		t.Error("archive created _archive/")
	}
}

// Inbound links and wikilinks in read-only bundles stay byte-identical and are listed with the reason in the
// dry-run, the apply output and the JSON.
func TestRenameListsReadOnlyInbound(t *testing.T) {
	root := guardedCatalogue(t)
	before := map[string]string{"pub/n.md": read(t, root, "pub/n.md"), "ext/n.md": read(t, root, "ext/n.md")}
	for _, mode := range []string{"--force", "--apply"} { // --force alone is still a dry run
		out := rename(t, root, "cur/a.md", "cur/b.md", mode)
		for _, want := range []string{"readonly-inbound  pub/n.md  link  ../cur/a.md  (pub: published copy of /src/pub",
			"readonly-inbound  pub/n.md  wikilink  [[a]]", "readonly-inbound  ext/n.md  wikilink  [[a]]  (ext: external bundle"} {
			if !strings.Contains(out, want) {
				t.Errorf("%q lacks %q", out, want)
			}
		}
		if mode == "--apply" {
			break
		}
	}
	for rel, text := range before {
		if got := read(t, root, rel); got != text {
			t.Errorf("%s changed:\n%s", rel, got)
		}
	}
	if got := read(t, root, "cur/n.md"); got != fm+"[a](b.md) [[b]]\n" {
		t.Errorf("cur/n.md:\n%s", got)
	}
}

func TestRenameReadOnlyInboundJSON(t *testing.T) {
	root := guardedCatalogue(t)
	_, raw, err := run(t, root, "rename", "cur/a.md", "cur/b.md", "--json")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"readonly_inbound"`, `"source": "pub/n.md"`, `"kind": "wikilink"`, `"reason": "ext: external bundle"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("JSON lacks %s:\n%s", want, raw)
		}
	}
	// no read-only bundle: the key is absent
	plain := matrix(t)
	if _, raw, err = run(t, plain, "rename", "old/a.md", "old/sub/a.md", "--json"); err != nil || strings.Contains(raw, "readonly_inbound") {
		t.Errorf("without read-only bundles: %v\n%s", err, raw)
	}
}

// A path field that names the moved file is no body link: the body-link pass leaves it as it is.
func TestRenameIgnoresPathFieldRows(t *testing.T) {
	field := "---\ntype: Note\nsuperseded_by: /b.md\n---\n[b](b.md)\n"
	root := tree(t, true, map[string]string{"cur/index.md": v03, "cur/a.md": field, "cur/b.md": fm + "x\n"})
	_, raw, err := run(t, root, "rename", "cur/b.md", "cur/c.md", "--json")
	if err != nil || !strings.Contains(raw, `"inbound": [{"source": "cur/a.md", "old": "b.md", "new": "c.md"}]`) {
		t.Fatalf("plan: %v\n%s", err, raw)
	}
	rename(t, root, "cur/b.md", "cur/c.md", "--apply")
	if got := read(t, root, "cur/a.md"); got != strings.Replace(field, "[b](b.md)", "[b](c.md)", 1) {
		t.Errorf("cur/a.md:\n%s", got)
	}
}

// A sync consumer in a read-only bundle keeps its `source=`: left byte-identical, listed as `sync`.
func TestRenameListsReadOnlySyncConsumers(t *testing.T) {
	root := guardedCatalogue(t)
	block := fm + "\n<!-- okf:sync id=blk source=/cur/a.md hash=0123456789ab -->\n> [!quote] copy\n<!-- okf:sync-body -->\ntext\n<!-- /okf:sync -->\n"
	for _, rel := range []string{"cur/s.md", "pub/s.md", "ext/s.md"} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(block), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, raw, err := run(t, root, "rename", "cur/a.md", "cur/b.md", "--json")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{`"source": "pub/s.md", "kind": "sync", "old": "source=/cur/a.md", "new": "source=/cur/b.md"`,
		`"source": "ext/s.md", "kind": "sync"`, `"sync_sources": [{"consumer": "cur/s.md", "blocks": 1}]`} {
		if !strings.Contains(raw, want) {
			t.Errorf("JSON lacks %s:\n%s", want, raw)
		}
	}
	rename(t, root, "cur/a.md", "cur/b.md", "--apply")
	for _, rel := range []string{"pub/s.md", "ext/s.md"} {
		if got := read(t, root, rel); got != block {
			t.Errorf("%s changed:\n%s", rel, got)
		}
	}
	if got := read(t, root, "cur/s.md"); !strings.Contains(got, "source=/cur/b.md") {
		t.Errorf("writable consumer not repointed:\n%s", got)
	}
}
