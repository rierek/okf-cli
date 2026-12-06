package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func emptyRegister(t *testing.T) *Register {
	t.Helper()
	reg, err := Read("demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	reg.File = "b/register.jsonl"
	return reg
}

func importFile(t *testing.T, reg *Register, name string) *Import {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", "import", name))
	if err != nil {
		t.Fatal(err)
	}
	return reg.PlanImport(string(text), nil)
}

func importedNames(imp *Import) []string {
	var names []string
	for _, i := range imp.Imported {
		names = append(names, i.Name)
	}
	return names
}

func skippedLines(imp *Import) []int {
	var lines []int
	for _, s := range imp.Skipped {
		lines = append(lines, s.Line)
	}
	return lines
}

func TestImportReadsEachShapeAsDraftTerms(t *testing.T) {
	for _, c := range []struct {
		file, shape string
		names       []string
		unreadable  []int // lines in the zone that match no pattern
		clashes     []int // entries that repeat an earlier entry of the file
	}{
		{"bullets.md", ShapeBullets, []string{"Briefing", "Pane", "Typ", "Technologie-Reifegrad", "Reifegrad-Karte", "Service",
			"Self-Service", "Aktivität–Kante", "Ein/Aus", "Ärger", "Kurz Ding", "Präsentation", "Folie", "Bericht", "Teil",
			"Waise", "Doppelt", "Kein Plan", "Altlast"}, []int{27, 28, 34}, []int{20, 26}},
		{"table.md", ShapeTable, []string{"Heron (grey)", "Swift", "Nest", "Tab Row", "Pipe", "Feder"}, []int{13, 14}, nil},
		{"linked.md", ShapeLinked, []string{"Gizmo", "Widget (blue)", "Plain"}, []int{14, 15, 16}, nil},
	} {
		t.Run(c.file, func(t *testing.T) {
			imp := importFile(t, emptyRegister(t), c.file)
			if imp.Shape != c.shape || imp.Plan.Refused() {
				t.Fatalf("shape %q, refusals %v", imp.Shape, imp.Plan.Refusals)
			}
			if got := importedNames(imp); !slices.Equal(got, c.names) {
				t.Errorf("imported %q, want %q", got, c.names)
			}
			var unreadable, clashes []int
			for _, s := range imp.Skipped {
				if s.Name == "" {
					unreadable = append(unreadable, s.Line)
				} else {
					clashes = append(clashes, s.Line)
				}
			}
			if !slices.Equal(unreadable, c.unreadable) || !slices.Equal(clashes, c.clashes) {
				t.Errorf("skipped unreadable %v clashing %v, want %v %v", unreadable, clashes, c.unreadable, c.clashes)
			}
			if len(imp.Plan.Changes) != len(c.names) {
				t.Errorf("one change per imported entry: %d", len(imp.Plan.Changes))
			}
			for _, ch := range imp.Plan.Changes {
				if ch.Entry.Status != StatusDraft || ch.Entry.Kind != KindTerm {
					t.Errorf("every imported term is a draft term: %+v", ch.Entry)
				}
			}
		})
	}
}

func TestImportSkipsWordsOfTheRegisterAndOfEarlierEntries(t *testing.T) {
	reg, _ := fixture(t)
	reg.File = "b/register.jsonl"
	text := "| term | definition |\n|---|---|\n" +
		"| Schablone | Clashes with the alias of two terms. |\n" +
		"| root | Clashes with a name, case-blind. |\n" +
		"| Wand | Fresh. |\n" +
		"| wand | Twin of the entry above. |\n" +
		"| Ordner | Fresh too. |\n"
	imp := reg.PlanImport(text, nil)
	if got := importedNames(imp); !slices.Equal(got, []string{"Wand", "Ordner"}) {
		t.Fatalf("imported %q", got)
	}
	by := map[int]Skipped{}
	for _, s := range imp.Skipped {
		by[s.Line] = s
	}
	if s := by[3]; s.Name != "Schablone" || !strings.Contains(s.Reason, "demo.trm.template#7b08") || !strings.Contains(s.Reason, "demo.trm.pattern#8d09") {
		t.Errorf("an alias clash names every term in the way: %+v", s)
	}
	if s := by[4]; s.Term != "demo.trm.root#0a01" || !strings.Contains(s.Reason, "demo.trm.root#0a01") {
		t.Errorf("a name clash names the term: %+v", s)
	}
	if s := by[6]; !strings.Contains(s.Reason, "demo.trm.wand#"+imp.Imported[0].ID) {
		t.Errorf("a clash with an earlier entry names that term: %+v", s)
	}
	if len(imp.Skipped) != 3 {
		t.Errorf("skipped %+v", imp.Skipped)
	}
}

func TestImportTwiceImportsNothing(t *testing.T) {
	for _, file := range []string{"bullets.md", "table.md", "linked.md"} {
		first := importFile(t, emptyRegister(t), file)
		if len(first.Imported) == 0 {
			t.Fatalf("%s: nothing imported", file)
		}
		reg, err := Read("demo", []byte(first.Plan.Text()))
		if err != nil {
			t.Fatal(err)
		}
		reg.File = "b/register.jsonl"
		second := importFile(t, reg, file)
		if len(second.Imported) != 0 || len(second.Plan.Changes) != 0 {
			t.Errorf("%s: the second run imports %q", file, importedNames(second))
		}
		entries, repeats := len(first.Imported), 0
		for _, s := range first.Skipped {
			if s.Name != "" {
				entries++
			}
		}
		for _, s := range second.Skipped {
			if s.Term != "" {
				repeats++
			}
		}
		if repeats != entries {
			t.Errorf("%s: the second run skips %d entries naming a term, the file holds %d", file, repeats, entries)
		}
	}
}

func TestImportMapsBulletPartsToFields(t *testing.T) {
	text := "## Begriffe\n" +
		"- **Präsentation (Pres)** `deck` (gehört zu Folie) · *gilt*: Slides of a talk. More text, bzw. details. Vermeide: Vortrag, Show.\n" +
		"- **Folie** · *gilt*: One slide.\n" +
		"- **Waise** (gehört zu Feld) · *gilt*: Dangling parent.\n"
	imp := emptyRegister(t).PlanImport(text, nil)
	if len(imp.Imported) != 3 {
		t.Fatalf("%+v", imp)
	}
	byName := map[string]*Record{}
	for _, c := range imp.Plan.Changes {
		byName[c.Entry.Name] = c.Entry
	}
	folie, deck, waise := byName["Folie"], byName["Präsentation"], byName["Waise"]
	if deck.Name != "Präsentation" || deck.Summary != "Slides of a talk." || !strings.HasPrefix(deck.Description, "Slides of a talk. More text, bzw. details.") {
		t.Errorf("name, summary and description: %+v", deck)
	}
	if !slices.Equal(deck.Avoid, []string{"Vortrag", "Show"}) || len(deck.Aliases) != 2 || deck.Aliases[0].Name != "Pres" || deck.Aliases[1].Name != "deck" {
		t.Errorf("avoid and aliases: %+v", deck)
	}
	if !slices.Equal(deck.Parents, []string{folie.ID}) {
		t.Errorf("the parent comes later in the file and still resolves: %+v", deck.Parents)
	}
	if len(waise.Parents) != 0 || !strings.Contains(imp.Imported[2].Note, `parent "Feld"`) {
		t.Errorf("an unknown parent is left out with a note, the entries stay in file order: %+v %+v", waise.Parents, imp.Imported)
	}
}

func TestImportLinkedKeepsLinkAsDocumentationReference(t *testing.T) {
	imp := importFile(t, emptyRegister(t), "linked.md")
	rec := imp.Plan.Changes[0].Entry
	if rec.Name != "Gizmo" || len(rec.References) != 1 || rec.References[0] != (Reference{"documentation", "/pages/gizmo.md"}) {
		t.Errorf("%+v", rec)
	}
}

// A list line whose term is a link reads like a bold one: the label is the term, the target is the
// documentation reference, ` — `, ` - ` and `: ` separate the definition.
func TestImportLinkedLabelLines(t *testing.T) {
	text := "- [Facet](/f.md) — One side. More.\n- [Tier](https://x.org/t) - A level.\n- [Rung](/r.md): A step. → [other](/o.md)\n- [Bare] — no link\n"
	imp := emptyRegister(t).PlanImport(text, nil)
	if got := importedNames(imp); !slices.Equal(got, []string{"Facet", "Tier", "Rung"}) || !slices.Equal(skippedLines(imp), []int{4}) {
		t.Fatalf("%+v", imp)
	}
	for i, want := range []string{"/f.md", "https://x.org/t", "/o.md"} {
		if got := imp.Plan.Changes[i].Entry.References; len(got) != 1 || got[0] != (Reference{"documentation", want}) {
			t.Errorf("entry %d: %+v", i, got)
		}
	}
	if imp.Plan.Changes[0].Entry.Summary != "One side." {
		t.Errorf("%+v", imp.Plan.Changes[0].Entry)
	}
}

func TestImportRefusesFileWithoutEntries(t *testing.T) {
	imp := emptyRegister(t).PlanImport("# Title\n\nJust prose.\n", nil)
	if !imp.Plan.Refused() || len(imp.Plan.Changes) != 0 {
		t.Errorf("a file with no entry and no unreadable line is refused: %+v", imp.Plan)
	}
}

func TestImportReportsEntriesOfTheShapesItDidNotRead(t *testing.T) {
	text := "## Begriffe\n- **Alpha** · *gilt*: A.\n- **Beta** · *gilt*: B.\n\n" +
		"| term | definition |\n|---|---|\n| Gamma | G. |\n\n- **Delta** — D.\n"
	imp := emptyRegister(t).PlanImport(text, nil)
	if imp.Shape != ShapeBullets || !slices.Equal(importedNames(imp), []string{"Alpha", "Beta"}) {
		t.Fatalf("%s %q", imp.Shape, importedNames(imp))
	}
	want := []Skipped{
		{Line: 7, Name: "Gamma", Reason: "entry of shape table; file read as bullets"},
		{Line: 9, Name: "Delta", Reason: "entry of shape linked; file read as bullets"},
	}
	if !slices.Equal(imp.Skipped, want) {
		t.Errorf("skipped %+v", imp.Skipped)
	}
}

func TestImportReadsCRLF(t *testing.T) {
	bullets := "## Begriffe\r\n- **Folie** · *gilt*: One slide. (A-568) Vermeide: Dia.\r\n"
	imp := emptyRegister(t).PlanImport(bullets, nil)
	if len(imp.Imported) != 1 || len(imp.Skipped) != 0 {
		t.Fatalf("%+v", imp)
	}
	rec := imp.Plan.Changes[0].Entry
	if !slices.Equal(rec.Avoid, []string{"Dia"}) || rec.Summary != "One slide. (A-568)" {
		t.Errorf("avoid without the dot, the reference stays in the text: %+v", rec)
	}
	linked := "- **Gizmo** — A device. → [page](/g.md)\r\n- **Plain** — No link.\r\n"
	imp = emptyRegister(t).PlanImport(linked, nil)
	if len(imp.Imported) != 2 || len(imp.Skipped) != 0 || imp.Plan.Changes[0].Entry.References[0].Target != "/g.md" {
		t.Errorf("%+v", imp)
	}
}

func TestImportFirstEntryOfTheFileWinsAndTakesTheLaterParent(t *testing.T) {
	text := "## Begriffe\n" +
		"- **Kind** (gehört zu Vater) · *gilt*: First child.\n" +
		"- **Kind** · *gilt*: Twin.\n" +
		"- **Vater** · *gilt*: Father.\n"
	imp := emptyRegister(t).PlanImport(text, nil)
	if got := importedNames(imp); !slices.Equal(got, []string{"Kind", "Vater"}) || skippedLines(imp)[0] != 3 {
		t.Fatalf("imported %q skipped %+v", got, imp.Skipped)
	}
	kind, vater := imp.Plan.Changes[0].Entry, imp.Plan.Changes[1].Entry
	if kind.Summary != "First child." || !slices.Equal(kind.Parents, []string{vater.ID}) {
		t.Errorf("line 2 wins and takes the parent of line 4: %+v", kind)
	}
	if !strings.Contains(imp.Plan.Text(), `"parents": ["`+vater.ID+`"]`) {
		t.Errorf("the written line holds the parent:\n%s", imp.Plan.Text())
	}
}

func TestImportLeavesOutAParentThatWouldMakeALoop(t *testing.T) {
	text := "## Begriffe\n" +
		"- **Eins** (gehört zu Zwei) · *gilt*: One.\n" +
		"- **Zwei** (gehört zu Eins) · *gilt*: Two.\n" +
		"- **Selbst** (gehört zu Selbst) · *gilt*: Itself.\n"
	imp := emptyRegister(t).PlanImport(text, nil)
	if len(imp.Imported) != 3 || len(imp.Plan.Changes[0].Entry.Parents) != 1 || len(imp.Plan.Changes[1].Entry.Parents) != 0 ||
		!strings.Contains(imp.Imported[1].Note, "loop") || !strings.Contains(imp.Imported[2].Note, "loop") {
		t.Errorf("%+v", imp.Imported)
	}
}

func TestImportRefusalListsUnreadableLinesWhenNoEntryReads(t *testing.T) {
	imp := emptyRegister(t).PlanImport("## Begriffe\n- broken line\n", nil)
	if !imp.Plan.Refused() || !strings.Contains(imp.Plan.RefusalText(), "unreadable line 2: - broken line") {
		t.Errorf("%+v", imp.Plan.Refusals)
	}
}

func TestImportSecondFileSkipsWhatTheFirstTook(t *testing.T) {
	first := importFile(t, emptyRegister(t), "bullets.md")
	reg, err := Read("demo", []byte(first.Plan.Text()))
	if err != nil {
		t.Fatal(err)
	}
	reg.File = "b/register.jsonl"
	second := importFile(t, reg, "global.md")
	if got := importedNames(second); !slices.Equal(got, []string{"Capability"}) || len(second.Skipped) != 1 ||
		second.Skipped[0].Name != "Service" || !strings.Contains(second.Skipped[0].Reason, "demo.trm.service#") {
		t.Errorf("imported %q skipped %+v", got, second.Skipped)
	}
}

func TestImportReportsUnreadableLinesOfLosingZones(t *testing.T) {
	text := "## Begriffe\n- **Alpha** · *gilt*: A.\n- **Beta** · *gilt*: B.\n- broken bullet\n\n" +
		"| term | definition |\n|---|---|\n| Gamma | G. |\n| broken row |\n"
	imp := emptyRegister(t).PlanImport(text, nil)
	if imp.Shape != ShapeBullets || !slices.Equal(importedNames(imp), []string{"Alpha", "Beta"}) {
		t.Fatalf("%s %q", imp.Shape, importedNames(imp))
	}
	var unreadable []int
	for _, s := range imp.Skipped {
		if s.Name == "" {
			unreadable = append(unreadable, s.Line)
		}
	}
	if !slices.Equal(unreadable, []int{4, 9}) || !slices.Contains(skippedLines(imp), 8) {
		t.Errorf("the broken bullet and the broken row of the losing table show, Gamma too: %+v", imp.Skipped)
	}
	table := "| term | definition |\n|---|---|\n| Gamma | G. |\n| Delta | D. |\n| broken row |\n\n## Begriffe\n- broken bullet\n"
	imp = emptyRegister(t).PlanImport(table, nil)
	if imp.Shape != ShapeTable || !slices.Equal(skippedLines(imp), []int{5, 8}) {
		t.Errorf("a losing bullets zone shows too: %s %+v", imp.Shape, imp.Skipped)
	}
}

func TestImportSkipNamesTheFirstTermInTheWay(t *testing.T) {
	reg, _ := fixture(t)
	reg.File = "b/register.jsonl"
	// the name is free; the alias and the avoid entry clash, and the repeat inside the entry has no term
	text := "## Begriffe\n- **Neu** `root` · *gilt*: A new one. Vermeide: Neu.\n"
	imp := reg.PlanImport(text, nil)
	if len(imp.Imported) != 0 || len(imp.Skipped) != 1 || imp.Skipped[0].Term != "demo.trm.root#0a01" {
		t.Errorf("%+v", imp.Skipped)
	}
}
