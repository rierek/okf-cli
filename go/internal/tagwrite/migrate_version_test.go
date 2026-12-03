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
	for _, want := range []string{"own/index.md version-blocked", "own/a.md: link /own/b.md resolves only through the v0.2 catalogue reading",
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
