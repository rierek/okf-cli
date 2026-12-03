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
	if len(all.Files) != 2 || strings.Join(stepNames(all), " ") != "status sources links paths reserved tags timestamp version" {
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
		!strings.Contains(oe.Message, "status, sources, links, paths, reserved, tags, timestamp, version") {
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
	}, "a@b.c")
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
	r := migrate(t, root, "--step", "status", "--step", "sources")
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

// The git guard: --apply writes only files that git can restore.
func TestMigrateGitGuard(t *testing.T) {
	obsolete := "---\ntype: Note\nstatus: obsolete\n---\nBody.\n"
	apply := func(t *testing.T, root string) (error, string) {
		_, err := runErr(t, root, "migrate", "--apply", "--step", "status")
		if err == nil {
			return nil, ""
		}
		return err, okferr.As(err).Message
	}
	fixture := func(t *testing.T) string {
		return migrateCatalogue(t, "", map[string]string{"b/a.md": obsolete, "b/c.md": obsolete, "b/other.md": "---\ntype: Note\n---\nx\n", ".gitignore": "b/ign.md\n", "b/ign.md": obsolete}, "a@b.c")
	}
	t.Run("committed and tracked files are written, ignored ones are left out", func(t *testing.T) {
		root := fixture(t)
		r := migrate(t, root, "--step", "status", "--apply")
		if len(r.Files) != 2 || !strings.Contains(read(t, root, "b/a.md"), "deprecated") {
			t.Errorf("files %v", r.Files)
		}
		if read(t, root, "b/ign.md") != obsolete {
			t.Error("an ignored file was written")
		}
		found := false
		for _, f := range r.Findings {
			found = found || (f.Path == "b/ign.md" && f.Step == "git" && f.Kind == "ignored")
		}
		if !found {
			t.Errorf("no ignored finding: %+v", r.Findings)
		}
	})
	t.Run("a modified file refuses and nothing is written", func(t *testing.T) {
		root := fixture(t)
		writeAll(t, root, map[string]string{"b/a.md": obsolete + "edit\n"})
		_, msg := apply(t, root)
		if !strings.Contains(msg, "b/a.md (dirty)") || read(t, root, "b/c.md") != obsolete {
			t.Errorf("message %q; b/c.md = %q", msg, read(t, root, "b/c.md"))
		}
	})
	t.Run("a staged file refuses", func(t *testing.T) {
		root := fixture(t)
		writeAll(t, root, map[string]string{"b/c.md": obsolete + "staged\n"})
		gitIn(t, root, "a@b.c", "add", "b/c.md")
		if _, msg := apply(t, root); !strings.Contains(msg, "b/c.md (dirty)") {
			t.Errorf("message %q", msg)
		}
	})
	t.Run("an untracked file refuses", func(t *testing.T) {
		root := fixture(t)
		writeAll(t, root, map[string]string{"b/new.md": obsolete})
		_, msg := apply(t, root)
		if !strings.Contains(msg, "b/new.md (untracked)") || read(t, root, "b/a.md") != obsolete {
			t.Errorf("message %q", msg)
		}
	})
	t.Run("every blocking file is named", func(t *testing.T) {
		root := fixture(t)
		writeAll(t, root, map[string]string{"b/a.md": obsolete + "1\n", "b/c.md": obsolete + "2\n", "b/new.md": obsolete})
		_, msg := apply(t, root)
		for _, want := range []string{"b/a.md (dirty)", "b/c.md (dirty)", "b/new.md (untracked)", "3 file(s)"} {
			if !strings.Contains(msg, want) {
				t.Errorf("message lacks %q:\n%s", want, msg)
			}
		}
	})
	t.Run("a dirty file outside the plan does not block", func(t *testing.T) {
		root := fixture(t)
		writeAll(t, root, map[string]string{"b/other.md": "---\ntype: Note\n---\nchanged\n"})
		if err, msg := apply(t, root); err != nil {
			t.Errorf("refused: %s", msg)
		}
	})
	t.Run("a catalogue outside a work tree refuses and names the root", func(t *testing.T) {
		root := migrateCatalogue(t, "", map[string]string{"b/a.md": obsolete}, "")
		_, msg := apply(t, root)
		if !strings.Contains(msg, root) || !strings.Contains(msg, "git repository for rollback") || !strings.Contains(msg, "b/a.md (no-repository)") {
			t.Errorf("message %q", msg)
		}
		if read(t, root, "b/a.md") != obsolete {
			t.Error("a file was written")
		}
	})
	t.Run("a dry run lists the blocking files as findings and succeeds", func(t *testing.T) {
		root := fixture(t)
		writeAll(t, root, map[string]string{"b/a.md": obsolete + "edit\n", "b/new.md": obsolete})
		r := migrate(t, root, "--step", "status")
		kinds := map[string]string{}
		for _, f := range r.Findings {
			if f.Step == "git" {
				kinds[f.Path] = f.Kind
			}
		}
		if kinds["b/a.md"] != "dirty" || kinds["b/new.md"] != "untracked" {
			t.Errorf("git findings %v", kinds)
		}
	})
}

// Step paths: own-bundle values lose the bundle name, sibling-bundle values turn relative, bare
// values that only the v0.2 fallback finds get a leading `/`; anything else stays and is a finding.
func TestMigratePathsStep(t *testing.T) {
	legacy := "---\nokf_version: \"0.2\"\ndescription: d\n---\n"
	note := func(fields string) string { return "---\ntype: Note\n" + fields + "---\nBody.\n" }
	a := note("resource: /own/b.md\n" +
		"superseded_by: '/sib/x.md'  # replaced\n" +
		"sources:\n" +
		"  - resource: sub/c.md # bare, from the bundle root\n" +
		"    title: C\n" +
		"  - resource: ~/notes/x.md\n" +
		"  - resource: https://example.org/a\n" +
		"  - resource: /own/b.md#top\n" +
		"  - resource: all queries of project X\n")
	root := migrateCatalogue(t, "", map[string]string{
		"own/index.md": legacy, "sib/index.md": legacy,
		"own/b.md": note(""), "own/sub/c.md": note(""), "sib/x.md": note(""),
		"own/deep/a.md": a,
	}, "a@b.c")
	r := migrate(t, root, "--step", "paths", "--apply")
	if len(r.Files) != 1 || r.Steps[0].Files != 1 {
		t.Fatalf("files %+v steps %+v", r.Files, r.Steps)
	}
	want := note("resource: /b.md\n" +
		"superseded_by: '../../sib/x.md'  # replaced\n" +
		"sources:\n" +
		"  - resource: /sub/c.md # bare, from the bundle root\n" +
		"    title: C\n" +
		"  - resource: ~/notes/x.md\n" +
		"  - resource: https://example.org/a\n" +
		"  - resource: /b.md#top\n" +
		"  - resource: all queries of project X\n")
	if got := read(t, root, "own/deep/a.md"); got != want {
		t.Errorf("rewritten file:\n%s\nwant:\n%s", got, want)
	}
	var kinds []string
	for _, f := range r.Findings {
		kinds = append(kinds, f.Path+" "+f.Step+"/"+f.Kind)
	}
	if strings.Join(kinds, "\n") != "own/deep/a.md paths/not-a-bundle-path" {
		t.Errorf("findings %v", kinds)
	}
	gitIn(t, root, "a@b.c", "commit", "-aqm", "paths")
	again := migrate(t, root, "--step", "paths")
	if len(again.Files) != 0 || again.Steps[0].Files != 0 {
		t.Errorf("a second run plans %d file(s)", len(again.Files))
	}
}

func stepNames(r migrateReport) []string {
	var names []string
	for _, st := range r.Steps {
		names = append(names, st.Step)
	}
	return names
}

// Step reserved: frontmatter of a subdirectory index.md or a log.md that is empty or holds only
// okf_version goes, the body stays byte for byte; other keys stay and are a finding; the root
// index.md is never touched.
func TestMigrateReservedStep(t *testing.T) {
	rootIndex := "---\nokf_version: \"0.2\"\ndescription: d\n---\n\n# Root\n"
	root := migrateCatalogue(t, "", map[string]string{
		"b/index.md":        rootIndex,
		"b/one/index.md":    "---\nokf_version: \"0.2\"\n---\n\n# One\r\n\nBody\n",
		"b/two/index.md":    "---\n{}\n---\n# Two\n",
		"b/log.md":          "---\n---\n## Log\n",
		"b/three/index.md":  "---\ndescription: keep\ntimestamp: 2026-01-01T00:00:00Z\n---\n# Three\n",
		"b/four/index.md":   "---\nokf_version: \"0.2\"\n---\n",
		"b/five/index.md":   "# no frontmatter\n",
		"b/five/concept.md": "---\ntype: Note\n---\nBody\n",
	}, "a@b.c")
	r := migrate(t, root, "--step", "reserved", "--apply")
	if len(r.Files) != 4 || r.Steps[0].Step != "reserved" || r.Steps[0].Files != 4 {
		t.Fatalf("files %+v steps %+v", r.Files, r.Steps)
	}
	for path, want := range map[string]string{
		"b/index.md":       rootIndex,
		"b/one/index.md":   "\n# One\r\n\nBody\n",
		"b/two/index.md":   "# Two\n",
		"b/log.md":         "## Log\n",
		"b/three/index.md": "---\ndescription: keep\ntimestamp: 2026-01-01T00:00:00Z\n---\n# Three\n",
		"b/four/index.md":  "",
		"b/five/index.md":  "# no frontmatter\n",
	} {
		if got := read(t, root, path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if len(r.Findings) != 1 || r.Findings[0].Path != "b/three/index.md" || r.Findings[0].Kind != "reserved-frontmatter" ||
		!strings.Contains(r.Findings[0].Detail, "description, timestamp") {
		t.Errorf("findings %+v", r.Findings)
	}
}

// A file that another step edits keeps its frontmatter: the edit would be lost with the block.
func TestMigrateReservedKeepsFilesOtherStepsEdit(t *testing.T) {
	index := "---\n---\n# Idx\n\n## Citations\n\n- [A](a.md)\n"
	root := migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/s/index.md": index, "b/a.md": "---\ntype: Note\n---\nA\n"}, "a@b.c")
	r := migrate(t, root, "--step", "reserved", "--step", "sources", "--apply")
	if got := read(t, root, "b/s/index.md"); !strings.HasPrefix(got, "---\n") {
		t.Errorf("frontmatter was dropped from a file another step edits: %q", got)
	}
	if len(r.Findings) == 0 || r.Findings[0].Kind != "reserved-frontmatter" {
		t.Errorf("findings %+v", r.Findings)
	}
}

// Step tags: a scalar with commas becomes a flow list; a scalar without a comma, a list and a
// block scalar stay.
func TestMigrateTagsStep(t *testing.T) {
	note := func(tags string) string { return "---\ntype: Note\n" + tags + "---\nBody\n" }
	root := migrateCatalogue(t, "", map[string]string{
		"b/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"b/a.md":     note("tags: alpha, beta,gamma  # three\n"),
		"b/q.md":     note("tags: \"x, it's, 2024\"\n"),
		"b/one.md":   note("tags: alpha\n"),
		"b/list.md":  note("tags: [alpha, beta]\n"),
		"b/block.md": note("tags: |\n  a, b\n"),
	}, "a@b.c")
	r := migrate(t, root, "--step", "tags", "--apply")
	if len(r.Files) != 2 {
		t.Fatalf("files %+v", r.Files)
	}
	for path, want := range map[string]string{
		"b/a.md":     note("tags: [alpha, beta, gamma]  # three\n"),
		"b/q.md":     note("tags: [x, it's, '2024']\n"),
		"b/one.md":   note("tags: alpha\n"),
		"b/list.md":  note("tags: [alpha, beta]\n"),
		"b/block.md": note("tags: |\n  a, b\n"),
	} {
		if got := read(t, root, path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if len(r.Findings) != 1 || r.Findings[0].Path != "b/block.md" || r.Findings[0].Kind != "not-mechanical" {
		t.Errorf("findings %+v", r.Findings)
	}
}
