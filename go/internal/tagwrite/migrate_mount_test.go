package tagwrite_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// hullFiles is a bundle as its hull source holds it: own-name links, a sibling link, a catalogue-file
// link, a bare path field, a topic-root file and a reserved file with frontmatter.
func hullFiles() map[string]string {
	return map[string]string{
		"index.md":     "---\nokf_version: \"0.2\"\ndescription: d\n---\n# Own\n\n<!-- okf:index -->\n- [A](/own/sub/a.md)\n<!-- /okf:index -->\n",
		"top.md":       fm + "[a](/own/sub/a.md#h) [s](/sib/s.md \"T\") [t](</TYPES.md>) [my](</own/my note.md>)\n",
		"my note.md":   fm + "x\n",
		"sub/a.md":     "---\ntype: Note\nstatus: obsolete\nsuperseded_by: other.md\n---\n[gone](/own/gone.md)\n",
		"sub/other.md": fm + "x\n",
		"sub/index.md": "---\nokf_version: \"0.2\"\n---\n# Sub\n",
	}
}

// hullRoot is a hull source: the bundle files in a git repository, no catalogue marker.
func hullRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeAll(t, root, hullFiles())
	gitIn(t, root, "a@b.c", "init", "-q")
	gitIn(t, root, "a@b.c", "add", "-A")
	gitIn(t, root, "a@b.c", "commit", "-q", "-m", "fixture")
	return root
}

func prefixed(prefix string, files map[string]string) map[string]string {
	out := map[string]string{}
	for p, t := range files {
		out[prefix+p] = t
	}
	return out
}

func catalogueWith(t *testing.T, config string, extra map[string]string) string {
	files := map[string]string{
		"TYPES.md": "x\n", "sib/index.md": "---\nokf_version: \"0.3\"\n---\n", "sib/s.md": fm + "x\n",
	}
	for p, tx := range extra {
		files[p] = tx
	}
	return migrateCatalogue(t, config, files, "a@b.c")
}

func readTree(t *testing.T, dir string) map[string]string {
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.Contains(p, "/.git/") && strings.HasSuffix(p, ".md") {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dir, p)
			out[rel] = string(b)
		}
		return nil
	})
	return out
}

// R-0b in miniature: the hull source migrated with --mount and its copy migrated in catalogue mode
// hold the same bytes, also when the mount target is marked published.
func TestMigrateMountMatchesCatalogueMode(t *testing.T) {
	cat := catalogueWith(t, "[published]\nown = \"/src/own\"\n", nil)
	// the catalogue copy lives in `own2`; a copy of the catalogue without it runs the mount mode
	copyCat := catalogueWith(t, "", prefixed("own/", hullFiles()))
	hull := hullRoot(t)
	if err := os.MkdirAll(filepath.Join(cat, "own"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := migrate(t, hull, "--mount", filepath.Join(cat, "own"), "--apply")
	if !r.Applied {
		t.Fatal("not applied")
	}
	migrate(t, copyCat, "--apply")
	got, want := readTree(t, hull), readTree(t, filepath.Join(copyCat, "own"))
	for p, w := range want {
		if got[p] != w {
			t.Errorf("%s differs:\n--mount:\n%s\ncatalogue mode:\n%s", p, got[p], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("file sets differ: %d vs %d", len(got), len(want))
	}
	if !strings.Contains(got["top.md"], "[s](../sib/s.md \"T\") [t](<../TYPES.md>)") || !strings.Contains(got["index.md"], `okf_version: "0.3"`) {
		t.Errorf("not migrated:\n%s\n%s", got["top.md"], got["index.md"])
	}
	// nothing was written to the mount target
	if _, err := os.Stat(filepath.Join(cat, "own", "top.md")); err == nil {
		t.Error("the mount target was written")
	}
}

// A mount that names no bundle directory of a catalogue is refused before planning.
func TestMigrateMountRefusals(t *testing.T) {
	hull := hullRoot(t)
	cat := catalogueWith(t, "", nil)
	for _, mount := range []string{filepath.Join(cat, "nope", "x"), filepath.Join(t.TempDir(), "own"), filepath.Join(cat, "TYPES.md"), filepath.Join(cat, "_scratch")} {
		_, err := runErr(t, hull, "migrate", "--mount", mount)
		if e := okferr.As(err); e == nil || e.Kind != okferr.InvalidInput {
			t.Errorf("--mount %s: %v", mount, err)
		}
	}
	if got := read1(t, hull, "top.md"); got != hullFiles()["top.md"] {
		t.Error("a refused run wrote")
	}
}

// Without a mount a single bundle cannot read its own-name links: unresolvable, kept, version kept.
func TestMigrateWithoutMountKeepsOwnNameLinks(t *testing.T) {
	hull := hullRoot(t)
	r := migrate(t, hull, "--apply")
	var unresolvable, blocked bool
	for _, f := range r.Findings {
		unresolvable = unresolvable || (f.Step == "links" && f.Kind == "unresolvable" && f.Path == "top.md")
		blocked = blocked || (f.Step == "version" && f.Kind == "version-blocked")
	}
	if !unresolvable || !blocked {
		t.Errorf("findings: %+v", r.Findings)
	}
	if got := read1(t, hull, "top.md"); got != hullFiles()["top.md"] {
		t.Errorf("top.md changed:\n%s", got)
	}
	if got := read1(t, hull, "index.md"); !strings.Contains(got, `okf_version: "0.2"`) {
		t.Errorf("version bumped:\n%s", got)
	}
}

// A target below the root of a single bundle plans no bump and says so, mounted or not.
func TestMigrateVersionSkipsPartialScopeInSingleBundle(t *testing.T) {
	hull := hullRoot(t)
	r := migrate(t, hull, "sub", "--step", "version")
	if len(r.Files) != 0 {
		t.Errorf("planned %+v", r.Files)
	}
	var skipped bool
	for _, f := range r.Findings {
		skipped = skipped || (f.Step == "version" && f.Kind == "version-skipped")
	}
	if !skipped {
		t.Errorf("findings: %+v", r.Findings)
	}
}

// --mount is for a source outside the catalogue: the published copy itself, or any directory of the
// catalogue (also through a symbolic link), is refused and nothing is written.
func TestMigrateMountRefusesSourceInsideTheCatalogue(t *testing.T) {
	cat := catalogueWith(t, "[published]\nown = \"/src/own\"\n", prefixed("own/", hullFiles()))
	link := filepath.Join(t.TempDir(), "via-link")
	if err := os.Symlink(filepath.Join(cat, "own"), link); err != nil {
		t.Skip("no symlinks:", err)
	}
	for _, root := range []string{filepath.Join(cat, "own"), filepath.Join(cat, "own", "sub"), link} {
		_, err := runErr(t, root, "migrate", "--mount", filepath.Join(cat, "own"), "--apply")
		if e := okferr.As(err); e == nil || e.Kind != okferr.InvalidInput || !strings.Contains(e.Message, "outside the catalogue") {
			t.Errorf("--root %s: %v", root, err)
		}
	}
	if got := read1(t, cat, "own/top.md"); got != hullFiles()["top.md"] {
		t.Errorf("the published copy was written:\n%s", got)
	}
}

// A case-changed spelling of the catalogue (case-insensitive file system) is the same directory.
func TestMigrateMountRefusesCaseChangedCatalogueSpelling(t *testing.T) {
	cat := catalogueWith(t, "[published]\nown = \"/src/own\"\n", prefixed("own/", hullFiles()))
	parent := filepath.Dir(cat)
	swapped := filepath.Join(filepath.Dir(parent), strings.ToLower(filepath.Base(parent)), filepath.Base(cat))
	if swapped == cat {
		swapped = filepath.Join(filepath.Dir(parent), strings.ToUpper(filepath.Base(parent)), filepath.Base(cat))
	}
	if info, err := os.Stat(swapped); err != nil || swapped == cat {
		t.Skip("case-sensitive file system")
	} else if orig, _ := os.Stat(cat); !os.SameFile(info, orig) {
		t.Skip("case-sensitive file system")
	}
	_, err := runErr(t, filepath.Join(swapped, "own"), "migrate", "--mount", filepath.Join(cat, "own"), "--apply")
	if e := okferr.As(err); e == nil || e.Kind != okferr.InvalidInput {
		t.Errorf("case-changed root: %v", err)
	}
	if got := read1(t, cat, "own/top.md"); got != hullFiles()["top.md"] {
		t.Errorf("the published copy was written:\n%s", got)
	}
}
