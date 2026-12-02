package tagwrite_test

import (
	"strings"
	"testing"
)

const linksIndex = "<!-- okf:index -->\n- [A](/own/dir/a.md) - first\n- [T](/TYPES.md)\n<!-- /okf:index -->\n"

func linksCatalogue(t *testing.T) string {
	own := fm + "\n"
	return migrateCatalogue(t, "", map[string]string{
		"TYPES.md":       "x\n",
		"own/index.md":   "# Own\n\n" + linksIndex, // no frontmatter, a managed block
		"own/dir/a.md":   own + "[self](/own/dir/b.md) [sib](/sib/x.md \"Title\") [file](</TYPES.md#top>) [rel](b.md) [web](https://x.org/own/a.md)\n",
		"own/dir/b.md":   own + "x\n",
		"own/my note.md": own + "[l](/own/dir/a.md)\n",
		"own/ümlaut.md":  own + "x\n",
		"sib/index.md":   "---\nokf_version: \"0.3\"\n---\n",
		"sib/x.md":       own + "[back](/own/dir/a.md?q=1#h)\n",
		"sib/clash.md":   own + "x\n",
		"own/sib/c.md":   own + "x\n", // a directory of `own` named like the bundle `sib`
		"own/odd.md": own + "[enc](</own/my note.md>) [um](/own/ümlaut.md) [ok](/sib/clash.md) [amb](/sib/c.md) [gone](/own/dir/gone.md) [nope](/nowhere/x.md)\n" +
			"`[code](/own/dir/b.md)`\n```\n[fence](/own/dir/b.md)\n```\n<!-- [c](/own/dir/b.md) -->\n[[own/dir/b]] [anchor](#x)\n" +
			"<!-- okf:sync id=blk source=/own/dir/b.md hash=0123456789ab -->\n[s](/own/dir/b.md)\n<!-- /okf:sync -->\n",
	}, "a@b.c")
}

func TestMigrateLinksRewritesCatalogueAbsoluteLinks(t *testing.T) {
	root := linksCatalogue(t)
	r := migrate(t, root, "--step", "links", "--apply")
	if !r.Applied {
		t.Fatal("not applied")
	}
	if got := read1(t, root, "own/dir/a.md"); !strings.Contains(got, "[self](b.md) [sib](../../sib/x.md \"Title\") [file](<../../TYPES.md#top>) [rel](b.md) [web](https://x.org/own/a.md)") {
		t.Errorf("own/dir/a.md:\n%s", got)
	}
	if got := read1(t, root, "sib/x.md"); !strings.Contains(got, "[back](../own/dir/a.md?q=1#h)") {
		t.Errorf("sib/x.md:\n%s", got)
	}
	if got := read1(t, root, "own/index.md"); got != "# Own\n\n<!-- okf:index -->\n- [A](dir/a.md) - first\n- [T](../TYPES.md)\n<!-- /okf:index -->\n" {
		t.Errorf("own/index.md:\n%s", got)
	}
	odd := read1(t, root, "own/odd.md")
	for _, want := range []string{"[enc](<my%20note.md>)", "[um](ümlaut.md)", "[ok](../sib/clash.md)", "[amb](/sib/c.md)", "[gone](dir/gone.md)",
		"[nope](/nowhere/x.md)", "`[code](/own/dir/b.md)`", "[fence](/own/dir/b.md)", "<!-- [c](/own/dir/b.md) -->", "[[own/dir/b]]", "[anchor](#x)",
		"[s](/own/dir/b.md)\n<!-- /okf:sync -->"} {
		if !strings.Contains(odd, want) {
			t.Errorf("own/odd.md lacks %q:\n%s", want, odd)
		}
	}
	kinds := map[string]string{}
	for _, f := range r.Findings {
		if f.Step == "links" {
			kinds[f.Kind] += f.Path + " "
		}
	}
	for kind, path := range map[string]string{"ambiguous": "own/odd.md", "unresolvable": "own/odd.md", "dangling": "own/odd.md"} {
		if !strings.Contains(kinds[kind], path) {
			t.Errorf("no %s finding for %s: %v", kind, path, kinds)
		}
	}
	// a second run plans nothing
	again := migrate(t, root, "--step", "links")
	if len(again.Files) != 0 {
		t.Errorf("second run plans %d file(s)", len(again.Files))
	}
}

// A legacy bundle gets the same rule: a link that misses from its root reads through the catalogue.
func TestMigrateLinksInLegacyBundle(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{
		"leg/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"leg/a.md":     fm + "[x](/leg/b.md) [y](/other/c.md)\n",
		"leg/b.md":     fm + "x\n",
		"other/c.md":   fm + "x\n",
	}, "a@b.c")
	migrate(t, root, "--step", "links", "--apply")
	if got := read1(t, root, "leg/a.md"); !strings.Contains(got, "[x](b.md) [y](../other/c.md)") {
		t.Errorf("leg/a.md:\n%s", got)
	}
}
