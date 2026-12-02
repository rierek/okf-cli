package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

// planned is the fixture register planned with one new term, the ID search starting at start.
func planned(t *testing.T, start int, in NewTerm) (*Plan, *Register, []byte) {
	t.Helper()
	reg, data := fixture(t)
	reg.File = "b/register.jsonl"
	fixStart(t, start)
	return solo(reg).PlanAdd(in, nil), reg, data
}

// fixStart makes the ID search start at n for the rest of the test.
func fixStart(t *testing.T, n int) {
	saved := randomStart
	randomStart = func() int { return n }
	t.Cleanup(func() { randomStart = saved })
}

var term = NewTerm{Name: "Fähigkeit", Summary: "What a project can do."}

func TestAddGivesDraftTermWithTransliteratedHandleAndSortedLine(t *testing.T) {
	for _, start := range []int{0x0000, 0x3000, 0x9000} { // before, between and after the fixture's IDs
		p, _, data := planned(t, start, term)
		if p.Refused() || len(p.Changes) != 1 {
			t.Fatalf("start %x: plan %+v", start, p)
		}
		rec := p.Changes[0].Entry
		if rec.Handle != "demo.trm.faehigkeit" || rec.Status != "draft" || rec.Kind != KindTerm {
			t.Errorf("record %+v", rec)
		}
		old := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		got := strings.Split(strings.TrimSuffix(p.Text(), "\n"), "\n")
		if len(got) != len(old)+1 || !slices.IsSorted(got) {
			t.Errorf("start %x: want one more line, sorted (sort -c):\n%s", start, p.Text())
		}
		if i := slices.Index(got, rec.JSON()); i < 0 || !slices.Equal(slices.Delete(slices.Clone(got), i, i+1), old) {
			t.Errorf("start %x: the old lines must stay byte for byte around the new one", start)
		}
	}
}

func TestAddNeverDrawsATakenIDOrATombstone(t *testing.T) {
	for start, want := range map[int]string{0x5f06: "5f07", 0x0a01: "0a02", 0x2c03: "2c04"} {
		p, _, _ := planned(t, start, term)
		if got := p.Changes[0].ID; got != want {
			t.Errorf("start %04x: ID %s, want %s (5f06 is a tombstone, 0a01 and 2c03 are taken)", start, got, want)
		}
	}
}

func TestAddRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		in   NewTerm
		want string // text of a refusal; its Term is the existing term when there is one
		term string
	}{
		{"name taken", NewTerm{Name: "root", Summary: "S."}, `name "root" is taken`, "demo.trm.root#0a01"},
		{"name equals alias by slug", NewTerm{Name: "Catalogue-Root", Summary: "S."}, "alias", "demo.trm.root#0a01"},
		{"alias equals name", NewTerm{Name: "X", Summary: "S.", Aliases: []string{"ROOT@de"}}, `alias "ROOT" is taken`, "demo.trm.root#0a01"},
		{"alias equals avoid of other", NewTerm{Name: "X", Summary: "S.", Aliases: []string{"base dir"}}, "avoid entry", "demo.trm.root#0a01"},
		{"avoid equals name of other", NewTerm{Name: "X", Summary: "S.", Avoid: []string{"Template"}}, `avoid entry "Template" is taken`, "demo.trm.template#7b08"},
		{"avoid avoided by other", NewTerm{Name: "X", Summary: "S.", Avoid: []string{"Base Dir"}}, "avoid entry", "demo.trm.root#0a01"},
		{"own avoid is the name", NewTerm{Name: "Y", Summary: "S.", Avoid: []string{"Y"}}, "no avoid entry", ""},
		{"own alias is the name", NewTerm{Name: "Z", Summary: "S.", Aliases: []string{"Z@de"}}, `alias "Z" repeats name "Z"`, ""},
		{"one alias in two languages", NewTerm{Name: "W", Summary: "S.", Aliases: []string{"X@de", "X@en"}}, `alias "X" repeats alias "X"`, ""},
		{"no summary", NewTerm{Name: "V"}, "summary: required", ""},
		{"no slug", NewTerm{Name: "—", Summary: "S."}, "name: required", ""},
		{"bad status", NewTerm{Name: "V", Summary: "S.", Status: "review"}, "draft or approved", ""},
		{"unknown reference type", NewTerm{Name: "V", Summary: "S.", References: []string{"decision=/x/"}}, "documentation, architecture, code", ""},
		{"reference without target", NewTerm{Name: "V", Summary: "S.", References: []string{"code"}}, "use type=target", ""},
		{"unknown parent", NewTerm{Name: "V", Summary: "S.", Parents: []string{"Nothing"}}, `parent "Nothing"`, ""},
		{"ambiguous parent", NewTerm{Name: "V", Summary: "S.", Parents: []string{"Schablone"}}, "ambiguous", ""},
		{"approved under draft parent", NewTerm{Name: "V", Summary: "S.", Status: "approved", Parents: []string{"okf.toml"}}, "needs an approved parent", ""},
	} {
		p, _, _ := planned(t, 0x3000, c.in)
		if !p.Refused() || len(p.Changes) != 0 {
			t.Errorf("%s: must be refused without a change: %+v", c.name, p)
			continue
		}
		i := slices.IndexFunc(p.Refusals, func(r Refusal) bool { return strings.Contains(r.Message, c.want) })
		if i < 0 || p.Refusals[i].Term != c.term {
			t.Errorf("%s: want a refusal with %q naming %q, got %+v", c.name, c.want, c.term, p.Refusals)
		}
	}
}

func TestAddStoresFields(t *testing.T) {
	p, _, _ := planned(t, 0x3000, NewTerm{
		Name: "Feature", Summary: "A function.", Description: "More.", Status: "approved",
		Aliases: []string{"Funktion@de", "plain", "mail@x.org"}, Avoid: []string{"option"}, LanguageNeutral: true,
		Parents: []string{"Root", "demo.trm.root#0a01", "2c03"}, References: []string{"code=go/x.go", "documentation=/a/b/", "architecture=https://x.org/a=b"},
	})
	if p.Refused() {
		t.Fatalf("%+v", p.Refusals)
	}
	want := `{"id": "3000", "handle": "demo.trm.feature", "kind": "term", "name": "Feature", "aliases": [{"name": "Funktion", "lang": "de"}, {"name": "plain"}, {"name": "mail@x.org"}], "language_neutral": true, "summary": "A function.", "description": "More.", "status": "approved", "parents": ["0a01", "2c03"], "avoid": ["option"], "references": [{"type": "code", "target": "go/x.go"}, {"type": "documentation", "target": "/a/b/"}, {"type": "architecture", "target": "https://x.org/a=b"}]}`
	if got := p.Changes[0].Entry.JSON(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestDependentCheckRunsOnThePlanAndItsFindingsJoinIt(t *testing.T) {
	reg, _ := fixture(t)
	reg.File = "b/register.jsonl"
	var seen *Plan
	warn := func(p *Plan) []ImpactFinding {
		seen = p
		return []ImpactFinding{{Message: "other.trm.x uses it", Handle: "other.trm.x", Kind: FindingDependent}}
	}
	p := solo(reg).PlanAdd(term, warn)
	if seen != p || len(seen.Changes) != 1 || len(p.Findings) != 1 || p.Refused() {
		t.Fatalf("a warning finding joins the plan and leaves it applicable: %+v", p)
	}
	block := func(*Plan) []ImpactFinding {
		return []ImpactFinding{{Message: "broken pointer", Blocks: true, Kind: FindingDependent}}
	}
	p = solo(reg).PlanAdd(term, block)
	if !p.Refused() || p.RefusalText() != "broken pointer" || p.Apply(t.TempDir()) == nil {
		t.Errorf("a blocking finding must refuse the plan and its apply: %+v", p)
	}
	called := false
	solo(reg).PlanAdd(NewTerm{Name: "Root", Summary: "S."}, func(*Plan) []ImpactFinding { called = true; return nil })
	if called {
		t.Error("the check must not run on a refused plan")
	}
}

func openCopy(t *testing.T, data string) (string, *Register) {
	t.Helper()
	root := t.TempDir()
	write := func(rel, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".okf.toml", "[register]\nscope = \"demo\"\nfile = \"b/register.jsonl\"\n")
	if data != "" {
		write("b/register.jsonl", data)
	}
	reg, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, reg
}

func TestApplyWritesTheTextAndLeavesOtherLinesAlone(t *testing.T) {
	// hand-formatted lines, no newline at the end: a write must keep them as they are
	data := "{\"id\":\"1111\",  \"kind\":\"term\", \"name\":\"A\"}\n\n{\"kind\": \"term\", \"id\": \"3333\", \"name\": \"C\"}"
	root, reg := openCopy(t, data)
	fixStart(t, 0x2222)
	p := solo(reg).PlanAdd(NewTerm{Name: "B", Summary: "S."}, nil)
	if err := p.Apply(root); err != nil || !p.Applied {
		t.Fatalf("apply: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "b/register.jsonl"))
	want := "{\"id\":\"1111\",  \"kind\":\"term\", \"name\":\"A\"}\n\n" +
		`{"id": "2222", "handle": "demo.trm.b", "kind": "term", "name": "B", "summary": "S.", "status": "draft"}` + "\n" +
		"{\"kind\": \"term\", \"id\": \"3333\", \"name\": \"C\"}"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// the new line goes to the end of a file without a final newline, and that gets one
	fixStart(t, 0x4444)
	_, reg = openCopy(t, data)
	if text := solo(reg).PlanAdd(NewTerm{Name: "D", Summary: "S."}, nil).Text(); !strings.HasPrefix(text, data+"\n{\"id\": \"4444\"") {
		t.Errorf("append: %q", text)
	}
}

func TestApplyCreatesAMissingRegisterFileAndRefusesAChangedOne(t *testing.T) {
	root, reg := openCopy(t, "")
	p := solo(reg).PlanAdd(term, nil)
	if err := p.Apply(root); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "b/register.jsonl"))
	if string(got) != p.Changes[0].Entry.JSON()+"\n" {
		t.Errorf("new file: %q", got)
	}
	stale := solo(reg).PlanAdd(NewTerm{Name: "Other", Summary: "S."}, nil) // planned from the empty register
	if err := stale.Apply(root); err == nil || stale.Applied {
		t.Error("a plan made from an older file must not be applied")
	}
	if now, _ := os.ReadFile(filepath.Join(root, "b/register.jsonl")); string(now) != string(got) {
		t.Error("a refused apply must leave the file alone")
	}
}

func TestPlanWithoutRegisterIsRefused(t *testing.T) {
	root := t.TempDir()
	reg, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if p := solo(reg).PlanAdd(term, nil); !p.Refused() || p.Apply(root) == nil {
		t.Errorf("no [register] table: %+v", p)
	}
}

func TestPlanTextReplacesAndRemovesByLine(t *testing.T) {
	reg, data := fixture(t)
	reg.File = "b/register.jsonl"
	edited := *reg.ByID("7b08")[0]
	edited.Summary = "Changed."
	p := &Plan{reg: reg, Changes: []Change{
		{Op: OpReplace, ID: "7b08", Entry: &edited, at: edited.Line},
		{Op: OpRemove, ID: "5f06", at: reg.ByID("5f06")[0].Line},
	}}
	old := strings.SplitAfter(string(data), "\n")
	want := slices.Clone(old)
	want[edited.Line-1] = edited.JSON() + "\n"
	want[reg.ByID("5f06")[0].Line-1] = ""
	if got := p.Text(); got != strings.Join(want, "") {
		t.Errorf("got\n%s\nwant\n%s", got, strings.Join(want, ""))
	}
}

func TestRecordJSONIsTheLineFormOfTheFixture(t *testing.T) {
	reg, data := fixture(t)
	lines := strings.Split(string(data), "\n")
	for _, rec := range reg.Records {
		if got := rec.JSON(); got != lines[rec.Line-1] {
			t.Errorf("%s: got  %s\nwant %s", rec.ID, got, lines[rec.Line-1])
		}
	}
}

func TestSeveralAddsBeforeOneLineComeOutInIDOrder(t *testing.T) {
	reg, data := fixture(t)
	reg.File = "b/register.jsonl"
	add := func(id string) Change {
		return Change{Op: OpAdd, ID: id, Entry: &Record{ID: id, Kind: KindTerm, Name: "N" + id}}
	}
	// 6a07 is the first record after 5f06; the three go in front of it, handed over unordered
	p := &Plan{reg: reg, Changes: []Change{add("6000"), add("5f90"), add("5f07")}}
	got := strings.Split(strings.TrimSuffix(p.Text(), "\n"), "\n")
	if len(got) != len(strings.Split(strings.TrimSuffix(string(data), "\n"), "\n"))+3 || !slices.IsSorted(got) {
		t.Errorf("lines must be sorted (sort -c):\n%s", p.Text())
	}
}

func TestAddRefusesBlankAliasAndAvoidAndTrimsThem(t *testing.T) {
	for _, in := range []NewTerm{
		{Name: "X", Summary: "S.", Aliases: []string{"  "}},
		{Name: "X", Summary: "S.", Aliases: []string{"—"}},
		{Name: "X", Summary: "S.", Avoid: []string{" "}},
		{Name: "X", Summary: "S.", Avoid: []string{"…"}},
	} {
		if p, _, _ := planned(t, 0x3000, in); !p.Refused() {
			t.Errorf("%+v must be refused: a word without a letter or digit has no slug", in)
		}
	}
	p, _, _ := planned(t, 0x3000, NewTerm{Name: " X ", Summary: " S. ", Aliases: []string{" Y @de", " Z "}, Avoid: []string{" w "}})
	want := `{"id": "3000", "handle": "demo.trm.x", "kind": "term", "name": "X", "aliases": [{"name": "Y", "lang": "de"}, {"name": "Z"}], "summary": "S.", "status": "draft", "avoid": ["w"]}`
	if p.Refused() || p.Changes[0].Entry.JSON() != want {
		t.Errorf("values are trimmed: %+v", p)
	}
}

func TestPlanObjIsTheJSONFormWithRefusals(t *testing.T) {
	p, _, _ := planned(t, 0x3000, NewTerm{Name: "Root", Summary: "S."})
	out, err := pyjson.Marshal(p.Obj())
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{`"verb": "add"`, `"changes": []`, `"refusals": [{"message": "name \"Root\" is taken`, `"term": "demo.trm.root#0a01"`, `"applied": false`} {
		if !strings.Contains(got, want) {
			t.Errorf("plan form lacks %s:\n%s", want, got)
		}
	}
}
