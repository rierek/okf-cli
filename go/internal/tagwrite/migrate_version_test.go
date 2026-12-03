package tagwrite_test

import (
	"strings"
	"testing"
)

const legacyRoot = "---\nokf_version: \"0.2\"\ndescription: d  # keep\n---\n# Bundle\n"

func versionFindings(r migrateReport) (out []string) {
	for _, f := range r.Findings {
		if f.Step == "version" {
			out = append(out, f.Path+" "+f.Kind+" "+f.Detail)
		}
	}
	return out
}

// A clean legacy bundle (also _ctx) is bumped to the quoted 0.3 with every other byte kept; a
// declared 0.3 plans nothing; findings that are no fallback and no ambiguity do not block.
func TestMigrateVersionBumpsCleanBundle(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{
		"own/index.md": legacyRoot, "own/a.md": fm + "[gone](/own/gone.md) [web](https://x.org) [host](x)\n",
		"_ctx/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"new/index.md":  "---\nokf_version: \"0.3\"\n---\n", "new/a.md": fm + "x\n",
	}, "a@b.c")
	r := migrate(t, root, "--step", "version", "--apply")
	if got := read1(t, root, "own/index.md"); got != strings.Replace(legacyRoot, `"0.2"`, `"0.3"`, 1) {
		t.Errorf("own/index.md:\n%s", got)
	}
	if got := read1(t, root, "_ctx/index.md"); !strings.Contains(got, `okf_version: "0.3"`) {
		t.Errorf("_ctx/index.md:\n%s", got)
	}
	if got := diffOf(r, "new/index.md"); got != "" {
		t.Errorf("a 0.3 bundle was planned:\n%s", got)
	}
	// the run after is empty
	if again := migrate(t, root, "--step", "version"); len(again.Files) != 0 {
		t.Errorf("second run plans %d file(s)", len(again.Files))
	}
}

// A fallback that this run does not rewrite, or an ambiguous link, keeps the version and is named;
// with the steps links and paths in the run the fallbacks are rewritten and the bundle is bumped.
func TestMigrateVersionBlocks(t *testing.T) {
	files := map[string]string{
		"own/index.md": legacyRoot,
		"own/a.md":     fm + "[legacy](/own/b.md)\n",
		"own/b.md":     fm + "x\n",
		"own/dir/d.md": "---\ntype: Note\nsuperseded_by: sub/c.md\n---\nx\n", // found only from the bundle root
		"own/sub/c.md": fm + "x\n",
		"amb/index.md": legacyRoot, "amb/a.md": fm + "[x](/sib/c.md)\n", "amb/sib/c.md": fm + "x\n", "sib/index.md": legacyRoot, "sib/c.md": fm + "x\n",
		"noyaml/index.md": "# Bundle\n",
	}
	root := migrateCatalogue(t, "", files, "a@b.c")
	r := migrate(t, root, "--step", "version")
	got := strings.Join(versionFindings(r), "\n")
	for _, want := range []string{"own/index.md version-blocked", "own/a.md: link /own/b.md resolves only through the legacy catalogue reading",
		`own/dir/d.md: superseded_by "sub/c.md"`, "amb/a.md: ambiguous link /sib/c.md", "noyaml/index.md version-blocked", "no readable frontmatter"} {
		if !strings.Contains(got, want) {
			t.Errorf("findings lack %q:\n%s", want, got)
		}
	}
	// alone it plans no link or path change: only the clean bundle sib is bumped
	if len(r.Files) != 1 || r.Files[0].Path != "sib/index.md" {
		t.Errorf("--step version alone planned %+v", r.Files)
	}
	// all steps: own is bumped in one run (its fallbacks are rewritten), amb and noyaml are not
	all := migrate(t, root)
	if d := diffOf(all, "own/index.md"); !strings.Contains(d, `+okf_version: "0.3"`) {
		t.Errorf("own not bumped:\n%s", d)
	}
	if d := diffOf(all, "amb/index.md"); d != "" {
		t.Errorf("ambiguous bundle bumped:\n%s", d)
	}
}

// Findings that are no fallback and no ambiguity (dangling, unresolvable, not-a-bundle-path) do not block.
func TestMigrateVersionIgnoresNonBlockingFindings(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{
		"own/index.md": legacyRoot,
		"own/a.md":     "---\ntype: Note\nresource: ~/host.csv\n---\n[gone](/own/gone.md) [nope](/nowhere/x.md)\n",
	}, "a@b.c")
	r := migrate(t, root, "--step", "version")
	if d := diffOf(r, "own/index.md"); !strings.Contains(d, `+okf_version: "0.3"`) && !strings.Contains(d, `okf_version: "0.3"`) {
		t.Errorf("not bumped:\n%s", d)
	}
	for _, f := range versionFindings(r) {
		t.Errorf("unexpected finding %s", f)
	}
}

// A file whose frontmatter does not parse is not migrated, so it blocks the bump; an undeclared bundle
// is named as such.
func TestMigrateVersionBlocksUnreadableFrontmatter(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{
		"c/index.md": "---\ndescription: d\n---\n", "c/ok.md": fm + "x\n",
		"c/bad.md": "---\ntype: [unclosed\n---\n[l](/c/ok.md)\n",
	}, "a@b.c")
	r := migrate(t, root, "--apply")
	got := strings.Join(versionFindings(r), "\n")
	if !strings.Contains(got, "c/bad.md: unreadable frontmatter, links not migrated") || !strings.Contains(got, "c declares no okf_version") {
		t.Errorf("findings:\n%s", got)
	}
	if got := read1(t, root, "c/index.md"); strings.Contains(got, "okf_version") {
		t.Errorf("bumped:\n%s", got)
	}
}

// A target below the bundle root plans no bump and says so.
func TestMigrateVersionSkipsPartialScope(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{"own/index.md": legacyRoot, "own/sub/a.md": fm + "x\n"}, "a@b.c")
	r := migrate(t, root, "own/sub", "--step", "version")
	if len(r.Files) != 0 {
		t.Errorf("planned %+v", r.Files)
	}
	if got := strings.Join(versionFindings(r), "\n"); !strings.Contains(got, "own/index.md version-skipped") || !strings.Contains(got, "not fully in scope") {
		t.Errorf("findings:\n%s", got)
	}
}
