package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	aosFrom = "softarch.trm.aos#6b1b"
	// the origin register: AOS with the children A and B, a grandchild of A, a draft child, a term elsewhere
	enumOrigin = `{"id": "6b1b", "kind": "term", "name": "AOS", "summary": "S.", "status": "approved"}
{"id": "1c01", "kind": "term", "name": "Child A", "summary": "S.", "status": "approved", "parents": ["6b1b"]}
{"id": "2c02", "kind": "term", "name": "Child B", "summary": "S.", "status": "approved", "parents": ["6b1b"]}
{"id": "3c03", "kind": "term", "name": "Grand", "summary": "S.", "status": "approved", "parents": ["1c01"]}
{"id": "4c04", "kind": "term", "name": "Draft Child", "summary": "S.", "status": "draft", "parents": ["6b1b"]}
{"id": "5c05", "kind": "term", "name": "Elsewhere", "summary": "S.", "status": "approved"}
`
)

// enumRoot lays out the own register `ham` (one term, Thing, holding the field part = value, and a
// term reference to each of refs), the origin register `softarch`, and the extension field part.
func enumRoot(t *testing.T, field, value string, refs ...string) string {
	t.Helper()
	own := `{"id": "1b01", "handle": "ham.trm.thing", "kind": "term", "name": "Thing", "summary": "S.", "status": "approved", "part": "` + value + `"}` + "\n"
	for i, target := range refs {
		own += `{"id": "` + strings.Repeat(string(rune('a'+i)), 4) + `", "kind": "termref", "target": "` + target + `", "reach": "term"}` + "\n"
	}
	dir := acrossHost(t, "[registers]\nsoftarch = \"../../softarch.jsonl\"\n", map[string]string{
		"root/.okf.toml":       "[register]\nscope = \"ham\"\nfile = \"ham.jsonl\"\ninclude = [\"softarch\"]\n",
		"root/ham.jsonl":       own,
		"root/ham.schema.toml": "[term.fields]\npart = " + field + "\n",
		"softarch.jsonl":       enumOrigin,
	})
	return filepath.Join(dir, "root")
}

func enumFindings(t *testing.T, root string) []string {
	t.Helper()
	report, err := Validate(root, "data")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range report.Findings {
		out = append(out, string(f.Severity)+": "+f.Subject+": "+f.Message)
	}
	return out
}

func wantOneFinding(t *testing.T, got []string, part string) {
	t.Helper()
	if len(got) != 1 || !strings.Contains(got[0], part) {
		t.Errorf("want one finding with %q, got %q", part, got)
	}
}

func rewriteOrigin(t *testing.T, root, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "..", "softarch.jsonl"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

const (
	childField = `{ type = "enum", enum_from = "` + aosFrom + `" }`
	refA       = "softarch.trm.child-a#1c01"
	refB       = "softarch.trm.child-b#2c02"
)

func TestEnumValueMustBeAChildOfTheOrigin(t *testing.T) {
	root := enumRoot(t, childField, refA, refA)
	if got := enumFindings(t, root); len(got) != 0 {
		t.Errorf("a child of the origin is a value: %q", got)
	}
	root = enumRoot(t, childField, "softarch.trm.elsewhere#5c05", "softarch.trm.elsewhere#5c05")
	wantOneFinding(t, enumFindings(t, root), "is not a child of "+aosFrom)
	// no declared depth is depth children: a grandchild is no value
	root = enumRoot(t, childField, "softarch.trm.grand#3c03", "softarch.trm.grand#3c03")
	wantOneFinding(t, enumFindings(t, root), "is not a child of "+aosFrom)
}

func TestEnumDescendantsTakeAGrandchild(t *testing.T) {
	field := `{ type = "enum", enum_from = "` + aosFrom + `", enum_depth = "descendants" }`
	root := enumRoot(t, field, "softarch.trm.grand#3c03", "softarch.trm.grand#3c03")
	if got := enumFindings(t, root); len(got) != 0 {
		t.Errorf("a grandchild is a value with depth descendants: %q", got)
	}
}

func TestEnumFollowsTheCurrentOriginWithoutAChangeHere(t *testing.T) {
	root := enumRoot(t, childField, refB, refB)
	if got := enumFindings(t, root); len(got) != 0 {
		t.Fatalf("child B is a value: %q", got)
	}
	// moved out of the subtree
	rewriteOrigin(t, root, strings.Replace(enumOrigin, `"name": "Child B", "summary": "S.", "status": "approved", "parents": ["6b1b"]`, `"name": "Child B", "summary": "S.", "status": "approved", "parents": ["5c05"]`, 1))
	wantOneFinding(t, enumFindings(t, root), "is not a child of "+aosFrom)
	// deleted: the origin keeps a tombstone
	rewriteOrigin(t, root, strings.Replace(enumOrigin, `{"id": "2c02", "kind": "term", "name": "Child B", "summary": "S.", "status": "approved", "parents": ["6b1b"]}`, `{"id": "2c02", "kind": "removed"}`, 1))
	wantOneFinding(t, enumFindings(t, root), "was removed from register softarch")
	// a new child of the origin becomes a value at once
	rewriteOrigin(t, root, enumOrigin+`{"id": "6d06", "kind": "term", "name": "Child C", "summary": "S.", "status": "approved", "parents": ["6b1b"]}`+"\n")
	if err := os.WriteFile(filepath.Join(root, "ham.jsonl"), []byte(`{"id": "1b01", "handle": "ham.trm.thing", "kind": "term", "name": "Thing", "summary": "S.", "status": "approved", "part": "softarch.trm.child-c#6d06"}
{"id": "aaaa", "kind": "termref", "target": "softarch.trm.child-c#6d06", "reach": "term"}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := enumFindings(t, root); len(got) != 0 {
		t.Errorf("a new child is a value without a change in the dependent register: %q", got)
	}
}

func TestEnumStatusFilter(t *testing.T) {
	field := `{ type = "enum", enum_from = "` + aosFrom + `", enum_status = ["draft"] }`
	wantOneFinding(t, enumFindings(t, enumRoot(t, field, refA, refA)), "has the status approved, but the field accepts only terms with the status draft")
	field = `{ type = "enum", enum_from = "` + aosFrom + `", enum_status = ["approved"] }`
	if got := enumFindings(t, enumRoot(t, field, refA, refA)); len(got) != 0 {
		t.Errorf("a value with the filtered status passes: %q", got)
	}
}

func TestEnumStatusOfTheValueTermGivesNoWarning(t *testing.T) {
	// the origin is an own register: an own draft is a value, and approving it changes nothing
	own := `{"id": "1b01", "handle": "ham.trm.root", "kind": "term", "name": "Root", "summary": "S.", "status": "approved"}
{"id": "2b02", "handle": "ham.trm.leaf", "kind": "term", "name": "Leaf", "summary": "S.", "status": "draft", "parents": ["1b01"]}
{"id": "3b03", "handle": "ham.trm.user", "kind": "term", "name": "User", "summary": "S.", "status": "approved", "part": "ham.trm.leaf#2b02"}
`
	root := t.TempDir()
	for name, text := range map[string]string{
		".okf.toml":       "[register]\nscope = \"ham\"\nfile = \"ham.jsonl\"\n",
		"ham.jsonl":       own,
		"ham.schema.toml": "[term.fields]\npart = { type = \"enum\", enum_from = \"ham.trm.root#1b01\" }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, data := range []string{own, strings.Replace(own, `"name": "Leaf", "summary": "S.", "status": "draft"`, `"name": "Leaf", "summary": "S.", "status": "approved"`, 1)} {
		if err := os.WriteFile(filepath.Join(root, "ham.jsonl"), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := enumFindings(t, root); len(got) != 0 {
			t.Errorf("no finding, no warning, whatever the status of the value term: %q", got)
		}
	}
}

func TestEnumForeignDraftIsNoValue(t *testing.T) {
	draft := "softarch.trm.draft-child#4c04"
	root := enumRoot(t, childField, draft, draft)
	wantOneFinding(t, enumFindings(t, root), "drafts of other registers are not allowed as values")

	set, err := OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	p := set.PlanSet("Thing", []string{"part=" + draft}, nil)
	if !p.Refused() || !strings.Contains(p.Refusals[0].Message, "a foreign draft is no value") {
		t.Errorf("set refuses a foreign draft value: %+v", p.Refusals)
	}
}

func TestEnumValueOnAForeignTermNeedsTheReference(t *testing.T) {
	root := enumRoot(t, childField, refB)
	wantOneFinding(t, enumFindings(t, root), "does not reference")

	set, err := OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	if p := set.PlanSet("Thing", []string{"part=" + refA}, nil); !p.Refused() || !strings.Contains(p.Refusals[0].Message, "does not reference") {
		t.Errorf("set refuses a value on a term without the reference: %+v", p.Refusals)
	}
	ref := set.PlanReference(refB, "", "", nil)
	if ref.Refused() {
		t.Fatalf("%+v", ref.Refusals)
	}
	if err := ref.Apply(root); err != nil {
		t.Fatal(err)
	}
	if got := enumFindings(t, root); len(got) != 0 {
		t.Errorf("the reference makes the value valid: %q", got)
	}
}

func TestSetWritesAnEnumerationValueAndRemovesIt(t *testing.T) {
	root := enumRoot(t, childField, refA, refA, refB)
	set, err := OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	p := set.PlanSet("Thing", []string{"part=" + refB}, nil)
	if p.Refused() || len(p.Changes) != 1 || p.Changes[0].Entry.Extra["part"] != refB {
		t.Fatalf("a visible child is written: %+v", p)
	}
	p = set.PlanSet("Thing", []string{"part="}, nil)
	if p.Refused() || len(p.Changes) != 1 {
		t.Fatalf("an empty value removes the field: %+v", p)
	}
	if _, ok := p.Changes[0].Entry.Extra["part"]; ok {
		t.Errorf("the field is still there: %+v", p.Changes[0].Entry.Extra)
	}
	if set.Own.Records[0].Extra["part"] != refA {
		t.Errorf("planning changed the register as read")
	}
	p = set.PlanSet("Thing", []string{"part=softarch.trm.elsewhere#5c05"}, nil)
	if !p.Refused() || !strings.Contains(p.Refusals[0].Message, "is not a child of") {
		t.Errorf("a term outside the subtree is refused: %+v", p.Refusals)
	}
}

func TestAllowedListsTheCurrentValues(t *testing.T) {
	root := enumRoot(t, childField, refA)
	set, err := OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := set.Own.schema().Field(KindTerm, "part")
	values, ok := set.Allowed(f)
	if !ok || !slices.Equal(values, []string{refA, refB}) {
		t.Errorf("children, no foreign draft: %v %v", values, ok)
	}
	f.EnumDepth = "descendants"
	if values, _ = set.Allowed(f); !slices.Equal(values, []string{refA, refB, "softarch.trm.grand#3c03"}) {
		t.Errorf("descendants: %v", values)
	}
	set.Others = nil
	if values, ok = set.Allowed(f); ok || values != nil {
		t.Errorf("an origin register the host lacks has unknown values: %v %v", values, ok)
	}
}

func TestEnumOriginRegisterMissingIsANote(t *testing.T) {
	root := enumRoot(t, childField, refA)
	if err := os.WriteFile(filepath.Join(root, "..", "config", "okf", "config.toml"), []byte("[registers]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := Validate(root, "data")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 0 || !slices.ContainsFunc(report.Notes, func(n string) bool {
		return strings.Contains(n, "register softarch") && strings.Contains(n, "not checked")
	}) {
		t.Errorf("an unavailable origin gives a note and no finding: %+v %q", report.Findings, report.Notes)
	}
}

func TestEnumOriginThatIsAForeignDraftMakesEveryValueAnError(t *testing.T) {
	root := enumRoot(t, childField, refA, refA)
	rewriteOrigin(t, root, strings.Replace(enumOrigin, `"name": "AOS", "summary": "S.", "status": "approved"`, `"name": "AOS", "summary": "S.", "status": "draft"`, 1))
	wantOneFinding(t, enumFindings(t, root), "the term "+aosFrom+", which the field takes its values from, was removed or cannot be seen")
}

func TestSetCannotEmptyARequiredEnumField(t *testing.T) {
	field := `{ type = "enum", enum_from = "` + aosFrom + `", required = true }`
	set, err := OpenAll(enumRoot(t, field, refA, refA))
	if err != nil {
		t.Fatal(err)
	}
	if p := set.PlanSet("Thing", []string{"part="}, nil); !p.Refused() || !strings.Contains(p.Refusals[0].Message, "required field cannot be emptied") {
		t.Errorf("a required enumeration field is not emptied: %+v", p)
	}
}

func TestEnumChildBelowATermReferenceOfTheOrigin(t *testing.T) {
	// in the origin register a child names a term reference to the origin term as its parent
	origin := enumOrigin + `{"id": "7e07", "kind": "termref", "target": "` + aosFrom + `", "reach": "term"}
{"id": "8e08", "kind": "term", "name": "Child R", "summary": "S.", "status": "approved", "parents": ["7e07"]}
`
	value := "softarch.trm.child-r#8e08"
	root := enumRoot(t, childField, value, value)
	rewriteOrigin(t, root, origin)
	if got := enumFindings(t, root); len(got) != 0 {
		t.Errorf("a child under a reference to the origin term is a child: %q", got)
	}
}

func TestEnumValueOfAnotherScopeIsNoChildWhateverItsID(t *testing.T) {
	// 1c01 is a child of the origin, but ham.trm.child-a#1c01 names a term of another register
	root := enumRoot(t, childField, "ham.trm.child-a#1c01")
	wantOneFinding(t, enumFindings(t, root), "is not a child of "+aosFrom)
}
