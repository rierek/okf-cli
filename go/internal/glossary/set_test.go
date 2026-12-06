package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// planSet is the fixture register planned with one set.
func planSet(t *testing.T, term string, assignments ...string) (*Plan, []byte) {
	t.Helper()
	reg, data := fixture(t)
	reg.File = "b/register.jsonl"
	return solo(reg).PlanSet(term, assignments, nil), data
}

func TestSetChangesSeveralFieldsInOneReplacedLine(t *testing.T) {
	p, data := planSet(t, "Template", "summary=  A form.  ", "description=More.", "language_neutral=true")
	if p.Refused() || len(p.Changes) != 1 || p.Changes[0].Op != OpReplace {
		t.Fatalf("one replaced line: %+v", p)
	}
	want := `{"id": "7b08", "handle": "demo.trm.template", "kind": "term", "name": "Template", "aliases": [{"name": "Schablone"}], "language_neutral": true, "summary": "A form.", "description": "More.", "status": "approved"}`
	if got := p.Changes[0].Entry.JSON(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	old, text := strings.SplitAfter(string(data), "\n"), strings.SplitAfter(p.Text(), "\n")
	for i := range old {
		if (i == p.Changes[0].at-1) == (old[i] == text[i]) {
			t.Errorf("line %d: only the replaced line may differ:\n%q\n%q", i+1, old[i], text[i])
		}
	}
}

func TestSetReplacesAListAsAWholeAndEmptiesIt(t *testing.T) {
	p, _ := planSet(t, "Root", "aliases=Stamm@de, catalogue root", "avoid=", "references=code=go/x.go,documentation=/a/")
	if p.Refused() {
		t.Fatal(p.Refusals)
	}
	got := p.Changes[0].Entry
	if !slices.Equal(got.Aliases, []Alias{{Name: "Stamm", Lang: "de"}, {Name: "catalogue root"}}) || len(got.Avoid) != 0 ||
		!slices.Equal(got.References, []Reference{{"code", "go/x.go"}, {"documentation", "/a/"}}) {
		t.Errorf("lists must be the given ones, not merged: %+v", got)
	}
	if p, _ = planSet(t, "okf.toml", "parents="); len(p.Changes[0].Entry.Parents) != 0 {
		t.Errorf("an empty value empties the list: %+v", p.Changes[0].Entry)
	}
}

func TestSetRefusals(t *testing.T) {
	for _, c := range []struct {
		name  string
		term  string
		args  []string
		want  string // text of a refusal; term is the existing term it names, if any
		term2 string
	}{
		{"handle", "Root", []string{"handle=x"}, "system field", ""},
		{"kind", "Root", []string{"kind=x"}, "system field", ""},
		{"id", "Root", []string{"id=ffff"}, "system field", ""},
		{"name", "Root", []string{"name=x"}, "rename", ""},
		{"unknown field", "Root", []string{"members=0a01"}, "unknown", ""},
		{"no equals", "Root", []string{"summary"}, "use field=value", ""},
		{"field twice", "Root", []string{"summary=A.", "summary=B."}, "twice", ""},
		{"nothing", "Root", nil, "nothing to set", ""},
		{"draft from draft", "Pattern", []string{"status=draft"}, "start value", ""},
		{"draft from approved", "Root", []string{"status=draft"}, "start value", ""},
		{"deprecated", "Root", []string{"status=deprecated"}, "only approved", ""},
		{"empty summary", "Root", []string{"summary= "}, "summary: required", ""},
		{"bad bool", "Root", []string{"language_neutral=yes"}, "true or false", ""},
		{"draft child as parent", "Root", []string{"parents=okf.toml"}, "needs an approved parent", ""},
		{"own parent", "Root", []string{"parents=Root"}, "own parent", ""},
		{"draft parent of approved", "Template", []string{"parents=Pattern"}, "needs an approved parent", ""},
		{"publish under draft parent", "Pattern", []string{"status=approved", "parents=okf.toml"}, "needs an approved parent", ""},
		{"alias is name of other", "Root", []string{"aliases=Template"}, `alias "Template" is taken`, "demo.trm.template#7b08"},
		{"alias is avoid of other", "Template", []string{"aliases=base dir"}, "avoid entry", "demo.trm.root#0a01"},
		{"avoid avoided by other", "Template", []string{"avoid=Base Dir"}, "avoid entry", "demo.trm.root#0a01"},
		{"avoid is own name", "Template", []string{"avoid=template"}, "no avoid entry", ""},
		{"blank alias", "Root", []string{"aliases=a, !"}, `alias "!"`, ""},
		{"unknown reference type", "Root", []string{"references=decision=/x/"}, "documentation, architecture, code", ""},
		{"no such term", "Nothing", []string{"summary=A."}, "no term", ""},
		{"a collection", "Configuration", []string{"summary=A."}, "is a collection", ""},
		{"a removed entry", "5f06", []string{"summary=A."}, "is a removed entry", ""},
		{"ambiguous term", "Schablone", []string{"summary=A."}, "ambiguous", ""},
	} {
		p, _ := planSet(t, c.term, c.args...)
		if !p.Refused() || len(p.Changes) != 0 {
			t.Errorf("%s: must be refused without a change: %+v", c.name, p)
			continue
		}
		i := slices.IndexFunc(p.Refusals, func(r Refusal) bool { return strings.Contains(r.Message, c.want) })
		if i < 0 || p.Refusals[i].Term != c.term2 {
			t.Errorf("%s: want a refusal with %q naming %q, got %+v", c.name, c.want, c.term2, p.Refusals)
		}
	}
}

func TestSetRefusesParentsThatMakeACycle(t *testing.T) {
	data := `{"id": "0001", "handle": "demo.trm.a", "kind": "term", "name": "A", "summary": "S.", "status": "approved"}
{"id": "0002", "handle": "demo.trm.b", "kind": "term", "name": "B", "summary": "S.", "status": "approved", "parents": ["0001"]}
{"id": "0003", "handle": "demo.trm.c", "kind": "term", "name": "C", "summary": "S.", "status": "approved", "parents": ["0002"]}
`
	reg, err := Read("demo", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	reg.File = "b/register.jsonl"
	for _, parent := range []string{"B", "C"} {
		if p := solo(reg).PlanSet("A", []string{"parents=" + parent}, nil); !p.Refused() || !strings.Contains(p.Refusals[0].Message, "cycle") {
			t.Errorf("A under %s (a descendant) must be refused as a cycle: %+v", parent, p)
		}
	}
	if p := solo(reg).PlanSet("C", []string{"parents=A,B"}, nil); p.Refused() {
		t.Errorf("a second ancestor makes no cycle: %+v", p.Refusals)
	}
}

func TestSetPublishesADraftWithApprovedParents(t *testing.T) {
	p, _ := planSet(t, "okf.toml", "status=approved")
	if p.Refused() || p.Changes[0].Entry.Status != StatusApproved {
		t.Fatalf("a draft under an approved parent is published: %+v", p)
	}
	p, _ = planSet(t, "Pattern", "status=approved")
	if p.Refused() || p.Changes[0].Entry.Status != StatusApproved {
		t.Fatalf("a draft without parents is published: %+v", p)
	}
}

func TestSetKeepsOwnWordsAndSkipsWhatItDoesNotChange(t *testing.T) {
	// the register holds "Schablone" on two terms; a summary change must not trip on it
	if p, _ := planSet(t, "Pattern", "summary=A form to follow, still."); p.Refused() {
		t.Errorf("a stored clash is not set's business: %+v", p.Refusals)
	}
	if p, _ := planSet(t, "Template", "aliases=Vorlage@de,Schablone"); p.Refused() {
		t.Errorf("an alias the term already has stays, a new one is checked: %+v", p.Refusals)
	}
	// the own old words are no clash with the new list
	if p, _ := planSet(t, "Root", "aliases=catalogue root,Wurzel@de,Stamm", "avoid=base dir"); p.Refused() {
		t.Errorf("own words are no clash: %+v", p.Refusals)
	}
}

func TestSetWithTheStoredValuesPlansNothing(t *testing.T) {
	p, _ := planSet(t, "Template", "summary=A form to fill in.", "status=approved")
	if p.Refused() || len(p.Changes) != 0 {
		t.Errorf("no change, no line: %+v", p)
	}
}

func TestSummaryOverThreeSentencesWritesWithAWarningNamingTheTerm(t *testing.T) {
	four := "One. Two! Three? Four."
	p, _ := planSet(t, "Template", "summary="+four)
	if p.Refused() || len(p.Changes) != 1 || len(p.Findings) != 1 || p.Findings[0].Blocks ||
		!strings.Contains(p.Findings[0].Message, "demo.trm.template") || p.Findings[0].Handle != "demo.trm.template" {
		t.Errorf("the write goes on, the warning names the term: %+v", p)
	}
	if p, _ = planSet(t, "Template", "summary=One. Two. Three"); len(p.Findings) != 0 {
		t.Errorf("three sentences are no warning: %+v", p.Findings)
	}
	if p, _ = planSet(t, "Template", "description="+four); len(p.Findings) != 0 {
		t.Errorf("only the summary is counted: %+v", p.Findings)
	}
	added, _, _ := planned(t, 0x3000, NewTerm{Name: "V", Summary: four})
	if added.Refused() || len(added.Findings) != 1 || added.Findings[0].Handle != "demo.trm.v" {
		t.Errorf("add warns alike: %+v", added)
	}
}

func TestDependentCheckFindingsJoinTheSummaryWarning(t *testing.T) {
	reg, _ := fixture(t)
	reg.File = "b/register.jsonl"
	warn := func(*Plan) []ImpactFinding {
		return []ImpactFinding{{Message: "other.trm.x uses it", Kind: FindingDependent}}
	}
	p := solo(reg).PlanSet("Template", []string{"summary=One. Two. Three. Four."}, warn)
	if len(p.Findings) != 2 {
		t.Errorf("the summary warning and the dependent finding both stay: %+v", p.Findings)
	}
}

func TestAddNormalisesWordsAlike(t *testing.T) {
	p, _, _ := planned(t, 0x3000, NewTerm{Name: " Feature ", Summary: "S.", Description: "  More.\n"})
	if p.Refused() || p.Changes[0].Entry.Description != "More." || p.Changes[0].Entry.Name != "Feature" {
		t.Errorf("name and description are trimmed: %+v", p)
	}
	p, _, _ = planned(t, 0x3000, NewTerm{Name: "—", Summary: "S.", Aliases: []string{" ! "}, Avoid: []string{" ? ", "?"}})
	var texts []string
	for _, r := range p.Refusals {
		texts = append(texts, r.Message)
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{"name: required", `alias " ! ": required`, `avoid entry " ? ": required`} {
		if !strings.Contains(all, want) {
			t.Errorf("want %q (raw input quoted) in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "repeats") || strings.Contains(all, "taken") {
		t.Errorf("blank words are refused once, not as repeats or clashes:\n%s", all)
	}
}

func TestAddAndSetAcceptTheReferenceTypesOfTheExtension(t *testing.T) {
	data := `{"id": "0001", "handle": "demo.trm.a", "kind": "term", "name": "A", "summary": "S.", "status": "draft"}` + "\n"
	root, reg := openCopy(t, data)
	if err := os.WriteFile(filepath.Join(root, "b", "register.schema.toml"), []byte("[references]\ntypes = [\"decision\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	p := solo(reg).PlanSet("A", []string{"references=decision=/x/,code=go/x.go"}, nil)
	if p.Refused() || !slices.Equal(p.Changes[0].Entry.References, []Reference{{"decision", "/x/"}, {"code", "go/x.go"}}) {
		t.Errorf("set takes core and extension types: %+v", p)
	}
	if p := solo(reg).PlanAdd(NewTerm{Name: "B", Summary: "S.", References: []string{"decision=/y/"}}, nil); p.Refused() {
		t.Errorf("add takes extension types: %+v", p.Refusals)
	}
	if p := solo(reg).PlanSet("A", []string{"references=ruling=/x/"}, nil); !p.Refused() || !strings.Contains(p.Refusals[0].Message, "documentation, architecture, code, decision") {
		t.Errorf("an unknown type names all types: %+v", p.Refusals)
	}
}

func TestSetKeepsTheExtensionFieldsOfTheReplacedLine(t *testing.T) {
	p, data := planSet(t, "Root", "summary=Changed.")
	if p.Refused() || len(p.Changes) != 1 {
		t.Fatal(p.Refusals)
	}
	got := p.Changes[0].Entry.JSON()
	if !strings.Contains(got, `"summary": "Changed.", "status": "approved", "avoid": ["base dir"], "references": [{"type": "documentation", "target": "/okf-cli/reference/configuration/"}], "aos_part": "other.trm.part#abcd"}`) {
		t.Errorf("the extension field stays, after the core fields: %s", got)
	}
	old, text := strings.SplitAfter(string(data), "\n"), strings.SplitAfter(p.Text(), "\n")
	if !slices.Equal(old[1:], text[1:]) {
		t.Error("only the line of Root changes")
	}
}

func TestSetNamesExtensionFieldsAndTrimsKeywordValues(t *testing.T) {
	data, err := os.ReadFile("testdata/register.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	root, _ := openCopy(t, string(data))
	if err := os.WriteFile(filepath.Join(root, "b", "register.schema.toml"), []byte("[term.fields]\naos_part = { type = \"string\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if p := solo(reg).PlanSet("Root", []string{"aos_part=x"}, nil); !p.Refused() || !strings.Contains(p.Refusals[0].Message, "does not change extension fields") {
		t.Errorf("a schema field is named as an extension field: %+v", p.Refusals)
	}
	if p := solo(reg).PlanSet("Root", []string{"nope=x"}, nil); !p.Refused() || !strings.Contains(p.Refusals[0].Message, "unknown") {
		t.Errorf("an undeclared field stays unknown: %+v", p.Refusals)
	}
	p := solo(reg).PlanSet("Pattern", []string{"status= approved ", "language_neutral= true "}, nil)
	if p.Refused() || p.Changes[0].Entry.Status != StatusApproved || !p.Changes[0].Entry.LanguageNeutral {
		t.Errorf("status and language_neutral values are trimmed: %+v", p)
	}
}

func TestAddCollectionNormalisesLikeAddTerm(t *testing.T) {
	reg, _ := fixture(t)
	reg.File = "b/register.jsonl"
	p := solo(reg).PlanAddCollection(NewCollection{Name: " Roots ", Summary: " S. ", Description: "  More.\n"}, nil)
	if p.Refused() || p.Changes[0].Entry.Name != "Roots" || p.Changes[0].Entry.Description != "More." {
		t.Errorf("name, summary and description are trimmed: %+v", p)
	}
	p = solo(reg).PlanAddCollection(NewCollection{Name: "—", Summary: " "}, nil)
	if len(p.Refusals) != 2 || !strings.Contains(p.Refusals[0].Message, "name: required") || !strings.Contains(p.Refusals[1].Message, "summary: required") {
		t.Errorf("a name without letters and a blank summary are refused: %+v", p.Refusals)
	}
}
