package tagwrite_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/spec"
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
	Verified []struct{ Path, By, At string }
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
		"timestamp": {[]string{"-timestamp: 2026-01-01", "+generated:", "by: human:a", "at: '2026-01-01T00:00:00Z'"}, []string{"deprecated", "+sources:"}},
	} {
		r := migrate(t, root, "--step", step, "--actor", "*=human:a")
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
	all := migrate(t, root, "--actor", "*=human:a")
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
// values that only the legacy fallback finds get a leading `/`; anything else stays and is a finding.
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
	if len(r.Findings) == 0 || r.Findings[0].Kind != "reserved-conflict" {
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

// --actor rules: the most specific selector wins, in the order of D88; a file no rule names stays.
func TestMigrateTimestampActorPrecedence(t *testing.T) {
	note := func(typ string) string {
		return "---\n" + typ + "timestamp: 2026-03-04T05:06:07Z\n---\nBody\n"
	}
	anchor := "---\ntype: TopicAnchor\n---\n"
	files := map[string]string{
		"b/index.md":               "---\nokf_version: \"0.2\"\n---\n",
		"b/plain.md":               note("type: Note\n"),
		"b/typeless.md":            note(""),
		"b/Other.md":               note("type: Guide\n"),
		"b/topics/topics.md":       anchor,
		"b/topics/t/n.md":          note("type: Note\n"),
		"b/topics/t/g.md":          note("type: Guide\n"),
		"b/topics/_archive/x/n.md": note("type: Note\n"),
		"b/_archive/old/n.md":      note("type: Note\n"),
		"b/_archive/old/topic.md":  note("type: Topic\n"),
		"b/_archive/topics/n.md":   note("type: Note\n"), // topics/ is no topic root in _archive/
		"c/index.md":               "---\nokf_version: \"0.2\"\n---\n",
		"c/topics/n.md":            note("type: Note\n"), // topics/ without an anchor is no topic root
		"c/_archive/n.md":          note("type: Note\n"),
	}
	root := migrateCatalogue(t, "", files, "a@b.c")
	args := []string{"--step", "timestamp", "--apply",
		"--actor", "Note@archive=archive:note", "--actor", "*@archive=archive:any",
		"--actor", "Note@topics,Topic@topics=process:topic", "--actor", "Note=human:note",
		"--actor", "*@topics=process:any-topic", "--actor", "*=human:anyone"}
	r := migrate(t, root, args...)
	by := map[string]string{
		"b/plain.md": "human:note", "b/Other.md": "human:anyone",
		"b/topics/t/n.md": "process:topic", "b/topics/t/g.md": "process:any-topic",
		"b/topics/_archive/x/n.md": "process:topic",
		"b/_archive/old/n.md":      "archive:note", "b/_archive/old/topic.md": "archive:any",
		"b/_archive/topics/n.md": "archive:note",
		"c/topics/n.md":          "human:note", "c/_archive/n.md": "archive:note",
	}
	if len(r.Files) != len(by) {
		t.Errorf("%d file(s) planned, want %d", len(r.Files), len(by))
	}
	for path, actor := range by {
		if got := read(t, root, path); !strings.Contains(got, "generated:\n  by: "+actor+"\n  at: '2026-03-04T05:06:07Z'\n") || strings.Contains(got, "timestamp") {
			t.Errorf("%s:\n%s\nwant by %s", path, got, actor)
		}
	}
	if got := read(t, root, "b/typeless.md"); got != files["b/typeless.md"] {
		t.Errorf("a typeless file is named by a rule: %q", got)
	}
	again := migrate(t, root, "--step", "timestamp", "--actor", "*=human:anyone")
	if len(again.Files) != 0 || len(again.Findings) != 1 || again.Findings[0].Path != "b/typeless.md" || again.Findings[0].Kind != "no-actor-rule" {
		t.Errorf("a second run plans %d file(s), %d finding(s)", len(again.Files), len(again.Findings))
	}
}

// `@topics` needs a topics.md of type TopicIndex (TopicAnchor is its former name): a topics.md of
// another type makes no topic root.
func TestMigrateTopicRootAcceptsBothTypeNames(t *testing.T) {
	note := "---\ntype: Note\ntimestamp: 2026-03-04T05:06:07Z\n---\nBody\n"
	idx := "---\nokf_version: \"0.2\"\n---\n"
	root := migrateCatalogue(t, "", map[string]string{
		"i/index.md": idx, "i/topics/topics.md": "---\ntype: TopicIndex\n---\n", "i/topics/n.md": note,
		"a/index.md": idx, "a/topics/topics.md": "---\ntype: TopicAnchor\n---\n", "a/topics/n.md": note,
		"o/index.md": idx, "o/topics/topics.md": "---\ntype: Note\n---\n", "o/topics/n.md": note,
	}, "a@b.c")
	migrate(t, root, "--step", "timestamp", "--apply", "--actor", "*@topics=process:topic", "--actor", "*=human:anyone")
	for path, actor := range map[string]string{"i/topics/n.md": "process:topic", "a/topics/n.md": "process:topic", "o/topics/n.md": "human:anyone"} {
		if got := read(t, root, path); !strings.Contains(got, "by: "+actor+"\n") {
			t.Errorf("%s:\n%s\nwant by %s", path, got, actor)
		}
	}
}

func TestMigrateTimestampWithoutARuleStays(t *testing.T) {
	typeless := "---\ntimestamp: 2026-03-04\n---\nBody\n"
	root := migrateCatalogue(t, "", map[string]string{
		"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/a.md": typeless,
		"b/n.md": "---\ntype: Note\ntimestamp: 2026-03-04\n---\nBody\n",
	}, "a@b.c")
	r := migrate(t, root, "--step", "timestamp", "--apply", "--actor", "Note=human:n", "--actor", "*=human:x", "--actor", "*@topics=human:t", "--verified", "*=human:x")
	if got := read(t, root, "b/a.md"); got != typeless {
		t.Errorf("a typeless file changed: %q", got)
	}
	if len(r.Findings) != 1 || r.Findings[0].Path != "b/a.md" || r.Findings[0].Kind != "no-actor-rule" {
		t.Errorf("findings %+v", r.Findings)
	}
	if len(r.Files) != 1 || r.Files[0].Path != "b/n.md" {
		t.Errorf("files %+v", r.Files)
	}
}

func TestMigrateTimestampInvalidActorRules(t *testing.T) {
	root := migrateCatalogue(t, "", map[string]string{"b/a.md": old}, "a@b.c")
	for _, rules := range [][]string{
		{"*=someone"}, {"*"}, {"=human:a"}, {"Note@elsewhere=human:a"}, {"@topics=human:a"}, {"*=human:a", "*=human:b"},
	} {
		args := []string{"migrate", "--step", "timestamp"}
		for _, r := range rules {
			args = append(args, "--actor", r)
		}
		_, err := runErr(t, root, args...)
		if oe := okferr.As(err); oe == nil || oe.Kind != okferr.InvalidInput {
			t.Errorf("--actor %v: err = %v, want invalid_input", rules, err)
		}
	}
}

// Values are copied as text: date-only gets a midnight, every other form stays as it is, quoted.
func TestMigrateTimestampValues(t *testing.T) {
	cases := map[string]string{
		"2026-01-05":                "'2026-01-05T00:00:00Z'",
		"2026-01-05T10:00:00Z":      "'2026-01-05T10:00:00Z'",
		"2026-01-05T10:00:00+02:00": "'2026-01-05T10:00:00+02:00'",
		"2026-01-05T10:00:00.250Z":  "'2026-01-05T10:00:00.250Z'",
		"'2026-01-05T10:00:00Z'":    "'2026-01-05T10:00:00Z'",
		"\"2026-01-05\"":            "'2026-01-05T00:00:00Z'",
		"soon":                      "soon",
	}
	files := map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n"}
	i := 0
	names := map[string]string{}
	for in := range cases {
		i++
		name := "b/" + string(rune('a'+i)) + ".md"
		names[in] = name
		files[name] = "---\ntype: Note\ntimestamp: " + in + "  # c\n---\nB\n"
	}
	root := migrateCatalogue(t, "", files, "a@b.c")
	migrate(t, root, "--step", "timestamp", "--apply", "--actor", "*=human:a")
	for in, want := range cases {
		got := read(t, root, names[in])
		if !strings.Contains(got, "generated:\n  by: human:a\n  at: "+want+"\n") {
			t.Errorf("timestamp %s:\n%s\nwant at: %s", in, got, want)
		}
	}
}

// generated stays when both fields exist; only timestamp goes.
func TestMigrateTimestampKeepsGenerated(t *testing.T) {
	both := "---\ntype: Note\ngenerated: {by: human:z, at: '2025-01-01T00:00:00Z'}\ntimestamp: 2026-01-01T00:00:00Z\n---\nB\n"
	root := migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/a.md": both}, "a@b.c")
	migrate(t, root, "--step", "timestamp", "--apply")
	if got, want := read(t, root, "b/a.md"), "---\ntype: Note\ngenerated: {by: human:z, at: '2025-01-01T00:00:00Z'}\n---\nB\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The topic root and the archive are read from the bundle root, so a bundle plans the same files
// inside a catalogue and on its own (criterion 10).
func TestMigrateTimestampSameInCatalogueAndSingleBundle(t *testing.T) {
	files := map[string]string{
		"index.md": "---\nokf_version: \"0.2\"\n---\n", "topics/topics.md": "---\ntype: TopicAnchor\n---\n",
		"topics/t/n.md": "---\ntype: Note\ntimestamp: 2026-01-01\n---\nB\n",
		"_archive/n.md": "---\ntype: Note\ntimestamp: 2026-01-02\n---\nB\n",
		"n.md":          "---\ntype: Note\ntimestamp: 2026-01-03\n---\nB\n",
	}
	args := []string{"--step", "timestamp", "--actor", "Note@topics=process:t", "--actor", "Note@archive=human:a", "--actor", "*=human:n"}
	inCat := map[string]string{}
	for p, c := range files {
		inCat["b/"+p] = c
	}
	catalogueRun := migrate(t, migrateCatalogue(t, "", inCat, "a@b.c"), args...)
	bundle := t.TempDir() // no .okf.toml: the root is a bundle of its own
	writeAll(t, bundle, files)
	for _, g := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-q", "-m", "fixture"}} {
		gitIn(t, bundle, "a@b.c", g...)
	}
	single := migrate(t, bundle, args...)
	if len(catalogueRun.Files) != 3 || len(single.Files) != 3 {
		t.Fatalf("files %d and %d, want 3", len(catalogueRun.Files), len(single.Files))
	}
	for _, f := range single.Files {
		if want := diffOf(catalogueRun, "b/"+f.Path); strings.ReplaceAll(want, "b/", "") != strings.ReplaceAll(f.Diff, "b/", "") {
			t.Errorf("%s differs:\n%s\nvs\n%s", f.Path, f.Diff, want)
		}
	}
}

// tierOf is the trust tier of a stored concept text.
func tierOf(text string) string { return spec.TrustTier(frontmatter.Read(text).Root) }

// The D88 call: only a file whose most specific selector carries a --verified actor gets an event.
func TestMigrateVerifiedFollowsTheWinningSelector(t *testing.T) {
	note := "---\ntype: Note\ntimestamp: 2026-03-04\n---\nB\n"
	root := migrateCatalogue(t, "", map[string]string{
		"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/topics/topics.md": "---\ntype: TopicAnchor\n---\n",
		"b/topics/t/n.md": note, "b/topics/_archive/x/n.md": note, "b/_archive/old/n.md": note, "b/outside.md": note,
	}, "a@b.c")
	r := migrate(t, root, "--step", "timestamp", "--apply",
		"--actor", "*@topics=process:working-topics", "--actor", "*@archive=human:erik", "--actor", "*=human:erik", "--verified", "*=human:erik")
	if len(r.Files) != 4 {
		t.Fatalf("files %+v", r.Files)
	}
	for _, p := range []string{"b/topics/t/n.md", "b/topics/_archive/x/n.md", "b/_archive/old/n.md"} {
		if got := read(t, root, p); strings.Contains(got, "verified") || !strings.Contains(got, "generated:") {
			t.Errorf("%s:\n%s", p, got)
		}
	}
	want := "---\ntype: Note\ngenerated:\n  by: human:erik\n  at: '2026-03-04T00:00:00Z'\nverified:\n  - by: human:erik\n    at: '2026-03-04T00:00:00Z'\n---\nB\n"
	if got := read(t, root, "b/outside.md"); got != want {
		t.Errorf("outside.md:\n%s\nwant:\n%s", got, want)
	}
	// Without --verified no file gets an event.
	root = migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/a.md": note}, "a@b.c")
	migrate(t, root, "--step", "timestamp", "--apply", "--actor", "*=human:erik")
	if got := read(t, root, "b/a.md"); strings.Contains(got, "verified") {
		t.Errorf("verified written without a rule:\n%s", got)
	}
}

// A winner that only --verified names has no generated.by to write: the file stays.
func TestMigrateVerifiedWinnerWithoutActorRule(t *testing.T) {
	note := "---\ntype: Note\ntimestamp: 2026-03-04\n---\nB\n"
	root := migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/a.md": note}, "a@b.c")
	r := migrate(t, root, "--step", "timestamp", "--apply", "--actor", "*=human:x", "--verified", "Note=human:y")
	if got := read(t, root, "b/a.md"); got != note || len(r.Findings) != 1 || r.Findings[0].Kind != "no-actor-rule" {
		t.Errorf("file %q findings %+v", got, r.Findings)
	}
}

// Existing entries stay, a single mapping becomes a list, an absent or null verified is created.
func TestMigrateVerifiedKeepsExistingEntries(t *testing.T) {
	at := "2026-03-04T00:00:00Z"
	head := "---\ntype: Note\ngenerated: {by: human:z, at: '2026-01-01T00:00:00Z'}\ntimestamp: " + at + "\n"
	event := "  - by: human:erik\n    at: '" + at + "'\n"
	for name, c := range map[string]struct{ verified, want string }{
		"absent":  {"", "verified:\n" + event},
		"mapping": {"verified: {by: team:a, at: 2026-02-01T00:00:00Z}\n", "verified:\n  - {by: team:a, at: 2026-02-01T00:00:00Z}\n" + event},
		"list":    {"verified:\n  - {by: team:a, at: 2026-02-01T00:00:00Z}\n", "verified:\n  - {by: team:a, at: 2026-02-01T00:00:00Z}\n  - {by: human:erik, at: '" + at + "'}\n"}, // the new item takes the style of the others
		"flow":    {"verified: [{by: team:a, at: 2026-02-01T00:00:00Z}]\n", "verified: [{by: team:a, at: 2026-02-01T00:00:00Z}, {by: human:erik, at: '" + at + "'}]\n"},
		"null":    {"verified:\n", "verified:\n" + event},
	} {
		t.Run(name, func(t *testing.T) {
			root := migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/a.md": head + c.verified + "---\nB\n"}, "a@b.c")
			migrate(t, root, "--step", "timestamp", "--apply", "--verified", "*=human:erik")
			want := "---\ntype: Note\ngenerated: {by: human:z, at: '2026-01-01T00:00:00Z'}\n" + c.want + "---\nB\n"
			if got := read(t, root, "b/a.md"); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// With generated and timestamp the event needs a timestamp that is not older than generated.at.
func TestMigrateVerifiedComparesInstants(t *testing.T) {
	for name, c := range map[string]struct {
		timestamp string
		verified  bool
	}{
		"older":           {"2026-01-01T00:00:00Z", false},
		"older by offset": {"2026-02-01T00:30:00+01:00", false}, // 2026-01-31T23:30Z
		"equal":           {"2026-02-01T00:00:00Z", true},
		"equal by offset": {"2026-02-01T01:00:00+01:00", true},
		"newer":           {"2026-03-01T00:00:00Z", true},
	} {
		t.Run(name, func(t *testing.T) {
			file := "---\ntype: Note\ngenerated: {by: human:z, at: '2026-02-01T00:00:00Z'}\ntimestamp: " + c.timestamp + "\n---\nB\n"
			root := migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/a.md": file}, "a@b.c")
			r := migrate(t, root, "--step", "timestamp", "--apply", "--verified", "*=human:erik")
			got := read(t, root, "b/a.md")
			if strings.Contains(got, "timestamp") || !strings.Contains(got, "generated: {by: human:z, at: '2026-02-01T00:00:00Z'}") {
				t.Errorf("timestamp not removed or generated changed:\n%s", got)
			}
			if has := strings.Contains(got, "verified"); has != c.verified {
				t.Errorf("verified written = %v, want %v:\n%s", has, c.verified, got)
			}
			kind := ""
			if len(r.Findings) == 1 {
				kind = r.Findings[0].Kind
			}
			if (kind == "timestamp-older-than-generated") == c.verified {
				t.Errorf("findings %+v", r.Findings)
			}
		})
	}
}

// A migration never lowers a tier: the file stays and is a finding; a human rule raises it.
func TestMigrateGuardsTheTrustTier(t *testing.T) {
	humanOld := "---\ntype: Note\nverified: {by: human:a, at: 2026-01-01T00:00:00Z}\ntimestamp: 2026-03-04T00:00:00Z\n---\nB\n"
	root := migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/a.md": humanOld}, "a@b.c")
	if tierOf(humanOld) != "human-reviewed" {
		t.Fatalf("fixture tier %s", tierOf(humanOld))
	}
	r := migrate(t, root, "--step", "timestamp", "--apply", "--actor", "*=human:erik")
	if got := read(t, root, "b/a.md"); got != humanOld || len(r.Findings) != 1 || r.Findings[0].Kind != "tier-drop" {
		t.Errorf("file %q findings %+v", got, r.Findings)
	}
	// A machine event would still lower human-reviewed ...
	r = migrate(t, root, "--step", "timestamp", "--apply", "--actor", "*=human:erik", "--verified", "*=team:fpa")
	if got := read(t, root, "b/a.md"); got != humanOld || len(r.Findings) != 1 || r.Findings[0].Kind != "tier-drop" {
		t.Errorf("machine verified: file %q findings %+v", got, r.Findings)
	}
	// ... a human one keeps it.
	r = migrate(t, root, "--step", "timestamp", "--apply", "--actor", "*=human:erik", "--verified", "*=human:erik")
	got := read(t, root, "b/a.md")
	if len(r.Findings) != 0 || tierOf(got) != "human-reviewed" || !strings.Contains(got, "generated:") {
		t.Errorf("human verified: %q findings %+v", got, r.Findings)
	}
}

// Over a mixed set and several rule sets no file's tier falls, and nothing reaches human-reviewed
// without a --verified rule with a human actor.
func TestMigrateTiersNeverFall(t *testing.T) {
	ts := "timestamp: 2026-03-04T00:00:00Z\n"
	files := map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n"}
	for i, v := range []string{
		"", "verified: {by: human:a, at: 2026-01-01T00:00:00Z}\n", "verified: {by: human:a, at: 2026-05-01T00:00:00Z}\n",
		"verified: {by: team:t, at: 2026-01-01T00:00:00Z}\n", "verified: {by: team:t, at: 2026-05-01T00:00:00Z}\n",
		"verified:\n  - {by: human:a, at: 2026-01-01T00:00:00Z}\n  - {by: team:t, at: 2026-05-01T00:00:00Z}\n",
		"verified: {by: nobody, at: 2026-05-01T00:00:00Z}\n",
		"generated: {by: human:z, at: '2026-04-01T00:00:00Z'}\nverified: {by: human:a, at: 2026-01-01T00:00:00Z}\n",
		"generated: {by: human:z, at: '2026-01-01T00:00:00Z'}\nverified: {by: human:a, at: 2026-02-01T00:00:00Z}\n",
	} {
		files["b/f"+string(rune('a'+i))+".md"] = "---\ntype: Note\n" + v + ts + "---\nB\n"
	}
	for name, verified := range map[string][]string{
		"none": nil, "human": {"--verified", "*=human:erik"}, "machine": {"--verified", "*=team:fpa"},
	} {
		t.Run(name, func(t *testing.T) {
			root := migrateCatalogue(t, "", files, "a@b.c")
			migrate(t, root, append([]string{"--step", "timestamp", "--apply", "--actor", "*=human:erik"}, verified...)...)
			for p, before := range files {
				after := read(t, root, p)
				if trustRank(tierOf(after)) < trustRank(tierOf(before)) {
					t.Errorf("%s: tier fell from %s to %s", p, tierOf(before), tierOf(after))
				}
				if tierOf(after) == "human-reviewed" && tierOf(before) != "human-reviewed" && name != "human" {
					t.Errorf("%s: raised to human-reviewed by rule set %s", p, name)
				}
			}
		})
	}
}

func trustRank(tier string) int {
	return map[string]int{"unverified": 0, "machine-confirmed": 1, "human-reviewed": 2}[tier]
}

// A timestamp after now would never be outdated as generated.at or verified.at: the file stays.
func TestMigrateTimestampInTheFutureStays(t *testing.T) {
	future := "---\ntype: Note\ntimestamp: 2099-01-01\n---\nB\n"
	both := "---\ntype: Note\ngenerated: {by: human:z, at: '2026-01-01T00:00:00Z'}\ntimestamp: 2099-01-01T00:00:00Z\n---\nB\n"
	root := migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/f.md": future, "b/g.md": both}, "a@b.c")
	for _, extra := range [][]string{nil, {"--verified", "*=human:erik"}} {
		r := migrate(t, root, append([]string{"--step", "timestamp", "--actor", "*=human:erik"}, extra...)...)
		kinds := map[string]string{}
		for _, f := range r.Findings {
			kinds[f.Path] = f.Kind
		}
		if kinds["b/f.md"] != "timestamp-in-future" || len(r.Verified) != 0 {
			t.Errorf("%v: findings %+v verified %+v", extra, r.Findings, r.Verified)
		}
		for _, f := range r.Files {
			if f.Path == "b/f.md" {
				t.Errorf("%v: the file with a future timestamp is planned", extra)
			}
		}
		if extra != nil && kinds["b/g.md"] != "timestamp-in-future" {
			t.Errorf("generated file: findings %+v", r.Findings)
		}
		if extra != nil && strings.Contains(diffOf(r, "b/g.md"), "+verified") {
			t.Errorf("a future verified event is planned:\n%s", diffOf(r, "b/g.md"))
		}
	}
	// --as-of moves "now": at 2100 the same value is in the past.
	spec.PinClock(time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
	t.Cleanup(func() { spec.PinClock(time.Time{}) })
	late := migrate(t, root, "--step", "timestamp", "--actor", "*=human:erik")
	if len(late.Files) != 2 || len(late.Findings) != 0 {
		t.Errorf("--as-of 2100: files %d findings %+v", len(late.Files), late.Findings)
	}
}

// The preview lists every file that gets a verified event, one by one.
func TestMigratePreviewListsEachVerifiedEvent(t *testing.T) {
	note := "---\ntype: Note\ntimestamp: 2026-03-04\n---\nB\n"
	root := migrateCatalogue(t, "", map[string]string{"b/index.md": "---\nokf_version: \"0.2\"\n---\n", "b/a.md": note, "b/c.md": note}, "a@b.c")
	r := migrate(t, root, "--step", "timestamp", "--actor", "*=human:erik", "--verified", "*=human:erik")
	if len(r.Verified) != 2 || r.Verified[0].Path != "b/a.md" || r.Verified[0].By != "human:erik" || r.Verified[1].Path != "b/c.md" || r.Verified[0].At != "2026-03-04T00:00:00Z" {
		t.Errorf("verified %+v", r.Verified)
	}
	text := run(t, root, "migrate", "--step", "timestamp", "--actor", "*=human:erik", "--verified", "*=human:erik")
	for _, want := range []string{"verified b/a.md: by human:erik at 2026-03-04T00:00:00Z\n", "verified b/c.md: by human:erik at 2026-03-04T00:00:00Z\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("preview lacks %q:\n%s", want, text)
		}
	}
	if none := migrate(t, root, "--step", "timestamp", "--actor", "*=human:erik"); len(none.Verified) != 0 {
		t.Errorf("verified without a rule: %+v", none.Verified)
	}
}
