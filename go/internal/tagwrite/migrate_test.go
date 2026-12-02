package tagwrite_test

import (
	"encoding/json"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// old carries all three things migrate settles: a legacy status, a timestamp and a citation section.
const old = "---\ntype: Note\nstatus: obsolete\ntimestamp: 2026-01-01\n---\nBody.\n\n## Sources\n\n- https://example.org/a\n"

type migrateReport struct {
	Applied bool
	Steps   []struct {
		Step  string
		Files int
	}
	Files    []struct{ Path, Diff string }
	Findings []struct{ Path, Step, Kind, Detail string }
	ReadOnly []struct {
		Bundle  string
		Skipped int
	} `json:"read_only"`
}

func migrate(t *testing.T, root string, args ...string) migrateReport {
	t.Helper()
	var r migrateReport
	if err := json.Unmarshal([]byte(run(t, root, append([]string{"migrate", "--json"}, args...)...)), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func diffOf(r migrateReport, path string) string {
	for _, f := range r.Files {
		if f.Path == path {
			return f.Diff
		}
	}
	return ""
}

// Each step plans its own edits only; without --step every step runs and a file is one change.
func TestMigrateStepsAlone(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{"b/a.md": old, "b/index.md": "---\ndescription: d\n---\n"}, "a@b.c")
	for step, want := range map[string]struct{ has, lacks []string }{
		"status":    {[]string{"+status: deprecated"}, []string{"+sources:", "generated:"}},
		"sources":   {[]string{"+sources:", "https://example.org/a"}, []string{"deprecated", "generated:"}},
		"timestamp": {[]string{"-timestamp: 2026-01-01", "+generated:", "by: human:a"}, []string{"deprecated", "+sources:"}},
	} {
		r := migrate(t, root, "--step", step)
		if len(r.Steps) != 1 || r.Steps[0].Step != step || r.Steps[0].Files != 1 || len(r.Files) != 1 {
			t.Fatalf("--step %s: steps %+v, %d file(s)", step, r.Steps, len(r.Files))
		}
		diff := diffOf(r, "b/a.md")
		for _, s := range want.has {
			if !strings.Contains(diff, s) {
				t.Errorf("--step %s: diff lacks %q:\n%s", step, s, diff)
			}
		}
		for _, s := range want.lacks {
			if strings.Contains(diff, s) {
				t.Errorf("--step %s: diff holds %q:\n%s", step, s, diff)
			}
		}
	}
	all := migrate(t, root)
	if len(all.Files) != 1 || len(all.Steps) != 3 || all.Steps[0].Step != "status" || all.Steps[1].Step != "sources" || all.Steps[2].Step != "timestamp" {
		t.Fatalf("all steps: %+v, %d file(s)", all.Steps, len(all.Files))
	}
	for _, s := range []string{"+status: deprecated", "+sources:", "+generated:"} {
		if !strings.Contains(diffOf(all, "b/a.md"), s) {
			t.Errorf("one change per file lacks %q:\n%s", s, diffOf(all, "b/a.md"))
		}
	}
	two := migrate(t, root, "--step", "sources", "--step", "status") // the fixed order, not the given one
	if len(two.Steps) != 2 || two.Steps[0].Step != "status" || two.Steps[1].Step != "sources" || len(two.Files) != 1 {
		t.Errorf("two steps: %+v", two.Steps)
	}
}

func TestMigrateUnknownStepListsTheKnownOnes(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{"b/a.md": old}, "")
	_, err := runErr(t, root, "migrate", "--step", "bogus")
	oe := okferr.As(err)
	if oe == nil || oe.Kind != okferr.InvalidInput || !strings.Contains(oe.Message, "bogus") ||
		!strings.Contains(oe.Message, "status, sources, timestamp") {
		t.Errorf("err = %v", err)
	}
}

// The scope is the §3.2 file set of the own bundles: files of assets/ and reserved files count,
// a file without frontmatter is left alone, an external bundle is skipped.
func TestMigrateScopeIsTheFileSet(t *testing.T) {
	obsolete := "---\ntype: Note\nstatus: obsolete\n---\nBody.\n"
	root := migrateCatalogue(t, "external = [\"ext\"]\n", map[string]string{
		"own/c.md":        obsolete,
		"own/assets/x.md": obsolete,
		"own/index.md":    "---\nstatus: obsolete\n---\n",
		"own/README.md":   "No frontmatter here.\n",
		"ext/c.md":        obsolete,
	}, "")
	r := migrate(t, root, "--step", "status", "--apply")
	var got []string
	for _, f := range r.Files {
		got = append(got, f.Path)
	}
	if strings.Join(got, " ") != "own/assets/x.md own/c.md own/index.md" {
		t.Errorf("files = %v", got)
	}
	if read(t, root, "ext/c.md") != obsolete || read(t, root, "own/README.md") != "No frontmatter here.\n" {
		t.Error("an external bundle or a file without frontmatter was written")
	}
	if !strings.Contains(read(t, root, "own/assets/x.md"), "status: deprecated") {
		t.Error("assets/x.md was not migrated")
	}
	if len(r.ReadOnly) != 1 || r.ReadOnly[0].Bundle != "ext" || r.ReadOnly[0].Skipped != 1 {
		t.Errorf("read_only = %+v", r.ReadOnly)
	}
}

// A finding names the file, the step, a kind and the detail.
func TestMigrateFindings(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{
		"b/odd.md": "---\ntype: Note\nstatus: moody\n---\n",
		"b/two.md": "---\ntype: Note\nsources: [{resource: x}]\n---\nBody.\n\n## Sources\n\n- https://example.org/a\n",
	}, "")
	r := migrate(t, root)
	want := map[string]string{"b/odd.md": "status/no-decision", "b/two.md": "sources/has-sources"}
	for _, f := range r.Findings {
		if want[f.Path] != f.Step+"/"+f.Kind || f.Detail == "" {
			t.Errorf("finding %+v", f)
		}
		delete(want, f.Path)
	}
	if len(want) > 0 {
		t.Errorf("missing findings %v", want)
	}
	if len(r.Files) != 0 {
		t.Errorf("a finding must not plan a change: %d file(s)", len(r.Files))
	}
}

// A published copy or an external bundle named as the target is refused with the guard's message
// and nothing is written.
func TestMigrateRefusesAGuardedTarget(t *testing.T) {
	obsolete := "---\ntype: Note\nstatus: obsolete\n---\nBody.\n"
	root := migrateCatalogue(t, guarded, map[string]string{"pub/a.md": obsolete, "ext/a.md": obsolete, "own/a.md": obsolete}, "")
	for target, want := range map[string]string{"pub": "published copy of /src/pub", "ext": "external bundle"} {
		_, err := runErr(t, root, "migrate", "--apply", target)
		oe := okferr.As(err)
		if oe == nil || oe.Kind != okferr.InvalidInput || !strings.Contains(oe.Message, "refusing to write into "+target) ||
			!strings.Contains(oe.Message, want) {
			t.Errorf("target %s: err = %v", target, err)
		}
		if read(t, root, target+"/a.md") != obsolete {
			t.Errorf("target %s was written", target)
		}
	}
}
