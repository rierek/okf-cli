package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// depHost lays out the origin root `o` (includes p), the dependent register `b` that references
// o's entries (mapped, not included by o), and the register `p` that o references. `u` is mapped to
// a file that does not exist. The user config maps every scope; XDG_CONFIG_HOME points at it.
func depHost(t *testing.T, withB bool) (o string) {
	return depHostWith(t, withB, false)
}

// depHostWith adds `d`, which only references b's collection: a dependent of o through b.
func depHostWith(t *testing.T, withB, withD bool) (o string) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"config/okf/config.toml": "[registers]\no = \"../../o/o.jsonl\"\np = \"../../p/p.jsonl\"\nu = \"../../u/u.jsonl\"\n",
		"o/.okf.toml":            "[register]\nscope = \"o\"\nfile = \"o.jsonl\"\ninclude = [\"p\"]\n",
		"o/o.jsonl": `{"id": "0001", "kind": "term", "name": "Root", "summary": "Top.", "status": "approved"}
{"id": "0002", "kind": "term", "name": "Child", "summary": "Below.", "status": "approved", "parents": ["0001"]}
{"id": "0003", "kind": "term", "name": "Leaf", "summary": "Not yet.", "status": "draft"}
{"id": "0004", "kind": "collection", "name": "Set", "summary": "S.", "members": ["0001"], "form": "list"}
{"id": "0005", "kind": "term", "name": "Other", "summary": "Else.", "status": "approved"}
{"id": "0006", "kind": "collection", "name": "Wide", "summary": "W.", "members": ["0007"], "form": "list"}
{"id": "0007", "kind": "termref", "target": "p.trm.top#0a01", "reach": "term"}
`,
		"p/.okf.toml": "[register]\nscope = \"p\"\nfile = \"p.jsonl\"\n",
		"p/p.jsonl": `{"id": "0a01", "kind": "term", "name": "Top", "summary": "P top.", "status": "approved"}
{"id": "0a02", "kind": "term", "name": "Pchild", "summary": "P child.", "status": "approved", "parents": ["0a01"]}
`,
	}
	if withB {
		files["config/okf/config.toml"] += "b = \"../../b/b.jsonl\"\n"
		files["b/.okf.toml"] = "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\ninclude = [\"o\"]\n"
		files["b/b.schema.toml"] = "[term.fields]\npart = { type = \"enum\", enum_from = \"o.trm.root#0001\" }\n"
		files["b/b.jsonl"] = `{"id": "b001", "kind": "termref", "target": "o.trm.root#0001", "reach": "subtree"}
{"id": "b002", "kind": "collection", "name": "Mine", "summary": "M.", "members": ["b001"], "form": "list"}
{"id": "b003", "kind": "colref", "name": "oset", "target": "o.col.set#0004"}
{"id": "b004", "kind": "term", "name": "Tied", "summary": "T.", "status": "approved", "part": "o.trm.child#0002"}
{"id": "b006", "kind": "termref", "target": "o.trm.leaf#0003", "reach": "term"}
{"id": "b007", "kind": "colref", "name": "owide", "target": "o.col.wide#0006"}
`
	}
	if withD {
		files["config/okf/config.toml"] += "d = \"../../d/d.jsonl\"\n"
		files["d/.okf.toml"] = "[register]\nscope = \"d\"\nfile = \"d.jsonl\"\ninclude = [\"b\"]\n"
		files["d/d.jsonl"] = `{"id": "d001", "kind": "colref", "name": "bmine", "target": "b.col.mine#b002"}` + "\n"
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	return filepath.Join(dir, "o")
}

func oRegister(t *testing.T, o string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(o, "o.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// mustSay checks that the output holds every part.
func mustSay(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(out, part) {
			t.Errorf("lacks %q:\n%s", part, out)
		}
	}
}

// stderr is the part of a run's output after `--- stderr`.
func stderr(out string) string {
	_, after, _ := strings.Cut(out, "--- stderr\n")
	return after
}

// quiet checks that a write prints nothing about dependents.
func quiet(t *testing.T, out string) {
	t.Helper()
	if !ok(out) || strings.Contains(out, "dependent register") {
		t.Errorf("must write without a dependent warning:\n%s", out)
	}
}

// R14, criteria 1, 2, 9, 10: rename writes the same bytes with or without the dependent, exits 0,
// lists the pointers of b and names what was not checked, among them the register `u` the host maps
// but cannot read.
func TestRenameWarnsAboutTheStalePointersOfADependent(t *testing.T) {
	o := depHost(t, true)
	out := run(t, o, "rename", "o.trm.root", "Wurzel")
	mustSay(t, out, "exit: 0\n",
		"dependent register b: b#b001 (reference, field target) holds o.trm.root#0001, which the rename makes stale",
		"dependent register b: b.col.mine#b002 (member, field members) holds o.trm.root#0001",
		"dependent register b: b.schema.toml (enum_from, field part) holds o.trm.root#0001",
		"dependent registers not checked: register 'u': ", "documents of other roots")
	written := oRegister(t, o)
	if !strings.Contains(written, `"handle": "o.trm.wurzel"`) {
		t.Errorf("the rename was not written:\n%s", written)
	}
	alone := depHost(t, false)
	if out := run(t, alone, "rename", "o.trm.root", "Wurzel"); !ok(out) || oRegister(t, alone) != written {
		t.Errorf("the warning changed the write:\n%s", out)
	}
	if got := stderr(out); strings.Contains(got, "b#b006") || strings.Contains(got, "oset") {
		t.Errorf("only pointers that hold the old handle are listed:\n%s", got)
	}
}

// Without a dependent a rename still names what the host could not check; an unrelated write
// prints nothing.
func TestRenameWithoutDependentNamesNotChecked(t *testing.T) {
	o := depHost(t, false)
	out := run(t, o, "rename", "o.trm.other", "Andere")
	mustSay(t, out, "exit: 0\n", "dependent registers not checked: register 'u': ")
	if strings.Contains(out, "dependent register ") {
		t.Errorf("no register uses the term:\n%s", out)
	}
}

func TestWritesThatChangeNothingForDependentsAreQuiet(t *testing.T) {
	o := depHost(t, true)
	quiet(t, run(t, o, "set", "o.trm.root", "summary=Changed."))
	quiet(t, run(t, o, "add", "--name", "Plain", "--summary", "S."))
	quiet(t, run(t, o, "add", "--name", "Draftkid", "--summary", "S.", "--parent", "o.trm.root"))
}

func TestImportWithParentWritesAndChecks(t *testing.T) {
	o := depHost(t, true)
	if err := os.WriteFile(filepath.Join(o, "imp.md"), []byte("## Begriffe\n- **Impkid** (gehört zu Root) · *gilt*: An imported child.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := run(t, o, "import", filepath.Join(o, "imp.md"))
	quiet(t, out)
	mustSay(t, out, "imported Impkid")
}

// Criterion 3: an approved child below a term that b references subtree-wise changes what b reaches.
func TestAddOfAnApprovedChildWarnsAboutWhatDependentsReach(t *testing.T) {
	o := depHost(t, true)
	out := run(t, o, "add", "--name", "Newkid", "--summary", "S.", "--parent", "o.trm.root", "--status", "approved")
	mustSay(t, out, "exit: 0\n",
		"dependent register b: collection b.col.mine#b002 now reaches o.trm.newkid#",
		"dependent register b: collection reference b.col.oset#b003 now reaches o.trm.newkid#",
		"dependent register b: term reference b#b001 now reaches o.trm.newkid\n",
		"dependent registers not checked: ")
	if !strings.Contains(oRegister(t, o), `"name": "Newkid"`) {
		t.Error("the term was not written")
	}
}

// Criterion 4: set of a field that b depends on (the hierarchy) prints what b loses and writes.
func TestSetOfParentsWarnsAboutReachAndEnumerationValues(t *testing.T) {
	o := depHost(t, true)
	out := run(t, o, "set", "o.trm.child", "parents=")
	mustSay(t, out, "exit: 0\n",
		"dependent register b: collection b.col.mine#b002 no longer reaches o.trm.child#0002",
		"dependent register b: term reference b#b001 no longer reaches o.trm.child\n",
		"dependent register b: b.trm.tied#b004: field part: o.trm.child#0002 is not a child of o.trm.root#0001")
	if strings.Contains(oRegister(t, o), `"name": "Child", "summary": "Below.", "status": "approved", "parents"`) {
		t.Error("the parents were not removed")
	}
}

// Criterion 11: approving a term shows the pointers of dependents that now reach it.
func TestApprovalShowsWhatItPublishesToDependents(t *testing.T) {
	o := depHost(t, true)
	out := run(t, o, "set", "o.trm.leaf", "status=approved")
	mustSay(t, out, "exit: 0\n",
		"dependent register b: b#b006 (reference, field target) reaches o.trm.leaf#0003 once it is approved",
		"dependent registers not checked: ")
	if !strings.Contains(oRegister(t, o), `"name": "Leaf", "summary": "Not yet.", "status": "approved"`) {
		t.Error("the status was not written")
	}
}

// Criteria 6 and 7.
func TestAssignAndUnassignWarnAboutDependentCollectionReferences(t *testing.T) {
	o := depHost(t, true)
	mustSay(t, run(t, o, "assign", "o.col.set", "o.trm.other"), "exit: 0\n",
		"dependent register b: collection reference b.col.oset#b003 now reaches o.trm.other#0005")
	out := run(t, o, "unassign", "o.col.set", "o.trm.root")
	mustSay(t, out, "exit: 0\n",
		"dependent register b: collection reference b.col.oset#b003 no longer reaches o.trm.root#0001",
		"dependent register b: collection reference b.col.oset#b003 no longer reaches o.trm.child#0002")
}

// Criterion 5: a reach change of o's term reference changes what b's collection reference reaches.
func TestReferenceReachChangeWarnsAboutDependents(t *testing.T) {
	o := depHost(t, true)
	out := run(t, o, "reference", "p.trm.top", "--reach", "subtree")
	mustSay(t, out, "exit: 0\n",
		"dependent register b: collection reference b.col.owide#b007 now reaches p.trm.pchild#0a02")
}

// Criterion 12: --json carries the warnings in the envelope.
func TestDependentWarningsGoToTheEnvelope(t *testing.T) {
	o := depHost(t, true)
	out := run(t, o, "rename", "o.trm.root", "Wurzel", "--json")
	mustSay(t, out, `"warnings": ["dependent register b: b#b001 (reference, field target) holds o.trm.root#0001`,
		"dependent registers not checked: ")
	if strings.Contains(stderr(out), "dependent register") {
		t.Errorf("an envelope run prints no note line:\n%s", out)
	}
}

// A host the check cannot read (broken user config) becomes a note: the write happens, exit 0.
func TestUnreadableHostIsANoteAndTheWriteHappens(t *testing.T) {
	root := rootCopy(t, "root")
	cfg := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cfg, "okf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "okf", "config.toml"), []byte("[registers\nbroken"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", cfg)
	before := registerFile(t, root)
	out := run(t, root, "set", "Pattern", "status=approved")
	mustSay(t, out, "exit: 0\n", "note: dependent registers not checked: ")
	if after := registerFile(t, root); after == before || !strings.Contains(after, `"description": "Draft: not yet agreed.", "status": "approved"`) {
		t.Errorf("the write did not happen:\n%s", after)
	}
}

// A register that reaches o only through another dependent is checked too.
func TestDependentsOfDependentsAreChecked(t *testing.T) {
	o := depHostWith(t, true, true)
	out := run(t, o, "set", "o.trm.child", "parents=")
	mustSay(t, out, "exit: 0\n", "dependent register d: collection reference d.col.bmine#d001 no longer reaches o.trm.child#0002")
}
