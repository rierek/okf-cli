package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/okferr"
)

const (
	staleOrigin = `{"id": "aa11", "kind": "term", "name": "Renamed", "summary": "S.", "status": "approved"}
{"id": "bb22", "kind": "collection", "name": "Group", "summary": "G.", "members": ["aa11"], "form": "list"}
`
	staleDependent = `{"id": "0001", "handle": "dep.trm.own", "kind": "term", "name": "Own", "summary": "O.", "status": "approved", "needs": ["orig.trm.old#aa11", "orig.trm.renamed#aa11", "ghost.trm.x#cc33", "dep.trm.stale-own#0001", "orig.trm.gone#dddd"], "one": "orig.trm.old#aa11", "text": "orig.trm.old#aa11"}
{"id": "0002", "kind": "termref", "target": "orig.trm.old#aa11", "reach": "term"}
{"id": "0003", "handle": "dep.col.group", "kind": "colref", "name": "Group", "target": "orig.col.older#bb22"}
`
	staleExtension = "[term.fields]\n" +
		"needs = { type = \"pointers\", scope = \"foreign\", target_kind = [\"term\"] }\n" +
		"one = { type = \"pointer\", scope = \"foreign\", target_kind = [\"term\"] }\n" +
		"text = { type = \"string\" }\n"
)

func staleSet(t *testing.T, mapping string) (*Set, string) {
	t.Helper()
	dir := acrossHost(t, "[registers]\n"+mapping, map[string]string{
		"dep/.okf.toml":            "[register]\nscope = \"dep\"\nfile = \"register.jsonl\"\ninclude = [\"orig\", \"ghost\"]\n",
		"dep/register.jsonl":       staleDependent,
		"dep/register.schema.toml": staleExtension,
		"orig.jsonl":               staleOrigin,
	})
	set, err := OpenAll(filepath.Join(dir, "dep"))
	if err != nil {
		t.Fatal(err)
	}
	return set, filepath.Join(dir, "dep")
}

func TestStaleHandlesAreTheForeignPointersWhoseHandleDiffersFromTheEntryOfTheID(t *testing.T) {
	set, _ := staleSet(t, "orig = \"../../orig.jsonl\"\n")
	stale, unavailable := set.StaleHandles()
	var got []string
	for _, s := range stale {
		got = append(got, s.Record.ID+" "+s.Field+" "+s.From+" "+s.To)
	}
	want := []string{
		"0001 needs orig.trm.old#aa11 orig.trm.renamed#aa11", // a list item; the current item and the unknown ID stay
		"0001 one orig.trm.old#aa11 orig.trm.renamed#aa11",   // a single pointer field
		"0002 target orig.trm.old#aa11 orig.trm.renamed#aa11",
		"0003 target orig.col.older#bb22 orig.col.group#bb22",
	}
	if !slices.Equal(got, want) { // a string field, an own-scope pointer and an ID the origin lacks are no stale pointers
		t.Errorf("stale handles:\n got %q\nwant %q", got, want)
	}
	if !slices.Equal(unavailable, []string{"ghost"}) {
		t.Errorf("unavailable scopes %q, want [ghost]", unavailable)
	}
}

func TestSkipNotesNameTheReasonAndLeaveScopesThatHaveANote(t *testing.T) {
	set, _ := staleSet(t, "orig = \"../../orig.jsonl\"\nextra = \"../../orig.jsonl\"\n")
	// ghost is included but unmapped (OpenAll noted it); extra is mapped but not included; nowhere is neither
	got := set.SkipNotes([]string{"ghost", "extra", "nowhere"})
	want := []string{
		"skip register 'extra': not in [register] include of .okf.toml",
		"skip register 'nowhere': no entry in okf.config.toml",
	}
	if !slices.Equal(got, want) {
		t.Errorf("skip notes %q, want %q (ghost keeps the note OpenAll gave it: %q)", got, want, set.Notes)
	}
}

func TestPlanHealReplacesTheHandleAndKeepsEverythingElse(t *testing.T) {
	set, _ := staleSet(t, "orig = \"../../orig.jsonl\"\n")
	plan, stale := set.PlanHeal()
	if len(stale) != 4 || len(plan.Changes) != 3 {
		t.Fatalf("stale %d, changes %d: want 4 pointers in 3 records", len(stale), len(plan.Changes))
	}
	text := plan.Text()
	for _, gone := range []string{`["orig.trm.old#`, `"one": "orig.trm.old#`, `"target": "orig.trm.old#`, "orig.col.older#"} {
		if strings.Contains(text, gone) {
			t.Errorf("%s survived in:\n%s", gone, text)
		}
	}
	for _, kept := range []string{`"text": "orig.trm.old#aa11"`, "ghost.trm.x#cc33", "dep.trm.stale-own#0001", "orig.trm.gone#dddd"} {
		if !strings.Contains(text, kept) {
			t.Errorf("%s must stay in:\n%s", kept, text)
		}
	}
	if set.Own.Records[0].Extra["one"] != "orig.trm.old#aa11" {
		t.Error("the register as read must stay as it was")
	}
	if again, _ := set.PlanHeal(); len(again.Changes) != 3 {
		t.Error("planning twice gives the same plan")
	}
}

func TestPlanHealOfAHealthyRegisterHasNoChange(t *testing.T) {
	set, _ := staleSet(t, "orig = \"../../orig.jsonl\"\n")

	reg, err := Read("dep", []byte(strings.ReplaceAll(strings.ReplaceAll(staleDependent, "orig.trm.old#", "orig.trm.renamed#"), "orig.col.older#", "orig.col.group#")))
	if err != nil {
		t.Fatal(err)
	}
	reg.Schema, reg.Declared, reg.File = set.Own.Schema, true, "register.jsonl"
	set.Own = reg
	if plan, stale := set.PlanHeal(); len(plan.Changes) != 0 || len(stale) != 0 {
		t.Errorf("nothing is stale: %d changes, %d stale", len(plan.Changes), len(stale))
	}
}

func TestPlanRenameHealsForeignHandlesAndRefusesAnIDOfSeveralRegisters(t *testing.T) {
	set, root := staleSet(t, "orig = \"../../orig.jsonl\"\n")
	rp, err := set.PlanRename(root, "Own", "Mine", nil)
	if err != nil || rp.Refused() {
		t.Fatalf("rename: %v %v", err, rp.RefusalText())
	}
	text := rp.Plan.Text()
	if strings.Contains(text, `"one": "orig.trm.old#`) || strings.Contains(text, `"target": "orig.trm.old#`) || !strings.Contains(text, `"name": "Mine"`) {
		t.Errorf("rename heals the foreign pointers of the whole register, the renamed record included:\n%s", text)
	}
	// aa11 is in the origin; give the own register a term of that ID and the bare ID names two entries
	set.Own.Records = append(set.Own.Records, Record{ID: "aa11", Kind: KindTerm, Name: "Twin", Line: 9})
	slices.SortStableFunc(set.Own.Records, func(a, b Record) int { return strings.Compare(a.ID, b.ID) })
	rp, err = set.PlanRename(root, "aa11", "Mine", nil)
	if err != nil || !rp.Refused() || !strings.Contains(rp.RefusalText(), `ambiguous: dep.trm.twin#aa11, orig.trm.renamed#aa11`) || len(rp.Changes) != 0 {
		t.Errorf("the ID of two registers is refused with both hits: %v %q", err, rp.RefusalText())
	}
}

func TestValidateDataReportsNoDuplicateForTheSameNameOrIDInTwoRegisters(t *testing.T) {
	dir := acrossHost(t, "[registers]\norig = \"../../orig.jsonl\"\n", map[string]string{
		"dep/.okf.toml": "[register]\nscope = \"dep\"\nfile = \"register.jsonl\"\ninclude = [\"orig\"]\n",
		// the same ID and the same name as the origin's term, in the own register
		"dep/register.jsonl": `{"id": "aa11", "handle": "dep.trm.renamed", "kind": "term", "name": "Renamed", "summary": "S.", "status": "approved"}` + "\n",
		"orig.jsonl":         staleOrigin,
	})
	report, err := Validate(filepath.Join(dir, "dep"), "data")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 0 {
		t.Errorf("two registers may hold the same name and ID: %+v", report.Findings)
	}
}

func TestValidateDataStaleHandleIsAWarningAndAnUnavailableRegisterANote(t *testing.T) {
	_, root := staleSet(t, "orig = \"../../orig.jsonl\"\n")
	report, err := Validate(root, "data")
	if err != nil {
		t.Fatal(err)
	}
	if report.Count(SeverityError) != 0 || report.Count(SeverityWarning) != 4 {
		t.Errorf("findings %+v: want four warnings and no error", report.Findings)
	}
	if !slices.Contains(report.Notes, "skip register 'ghost': no entry in okf.config.toml") {
		t.Errorf("notes %q: want the skip note of ghost", report.Notes)
	}
}

func TestApplyUpdateWritesNothingWhenTheRegisterOrADocumentDriftedSincePlan(t *testing.T) {
	const docOld, docNew = "old\n", "new\n"
	setup := func(t *testing.T) (root string, heal *Plan, edits []*DocEdit) {
		set, root := staleSet(t, "orig = \"../../orig.jsonl\"\n")
		if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "docs/a.md"), []byte(docOld), 0o644); err != nil {
			t.Fatal(err)
		}
		heal, _ = set.PlanHeal()
		return root, heal, []*DocEdit{{Path: "docs/a.md", Old: docOld, New: docNew}}
	}
	read := func(root, name string) string {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	root, heal, edits := setup(t)
	if err := os.WriteFile(filepath.Join(root, "register.jsonl"), []byte(staleDependent+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyUpdate(root, heal, edits); okferr.As(err).Kind != okferr.Drift || read(root, "docs/a.md") != docOld || heal.Applied {
		t.Errorf("a register that changed is drift and writes no document: %v", err)
	}

	root, heal, edits = setup(t)
	if err := os.WriteFile(filepath.Join(root, "docs/a.md"), []byte("hand edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyUpdate(root, heal, edits); okferr.As(err).Kind != okferr.Drift || read(root, "register.jsonl") != staleDependent || heal.Applied {
		t.Errorf("a document that changed is drift and writes no register: %v", err)
	}

	root, heal, edits = setup(t)
	if err := ApplyUpdate(root, heal, edits); err != nil || read(root, "docs/a.md") != docNew || strings.Contains(read(root, "register.jsonl"), `"target": "orig.trm.old#`) || !heal.Applied {
		t.Errorf("without drift both are written: %v", err)
	}
}

func TestForeignDraftHandleIsNeitherWarnedAboutNorWritten(t *testing.T) {
	set, _ := staleSet(t, "orig = \"../../orig.jsonl\"\n")
	set.Others[0].Records[0].Status = StatusDraft // aa11 of the origin is a draft now (R5)
	stale, _ := set.StaleHandles()
	plan, _ := set.PlanHeal()
	if len(stale) != 1 || stale[0].To != "orig.col.group#bb22" || !strings.Contains(plan.Text(), `"target": "orig.trm.old#aa11"`) {
		t.Errorf("only the collection pointer is stale: %+v, plan:\n%s", stale, plan.Text())
	}
}

func TestSkipNotesAtAKCRootNameThePublishedTable(t *testing.T) {
	set, _ := staleSet(t, "orig = \"../../orig.jsonl\"\nextra = \"../../orig.jsonl\"\n")
	set.Published = true
	if got := set.SkipNotes([]string{"extra"}); !slices.Equal(got, []string{"skip register 'extra': not in [register.copies]"}) {
		t.Errorf("skip notes %q", got)
	}
}
