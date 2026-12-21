package glossarycmd_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// termRefID is the ID of the one term reference of register file name whose target holds target.
func termRefID(t *testing.T, root, file, target string) string {
	t.Helper()
	for _, line := range strings.Split(readFile(t, root, file), "\n") {
		if strings.Contains(line, `"termref"`) && strings.Contains(line, target) {
			return regexp.MustCompile(`"id": "([0-9a-f]{4})"`).FindStringSubmatch(line)[1]
		}
	}
	t.Fatalf("no term reference to %s in %s", target, file)
	return ""
}

// countLines counts the lines of the register file that contain text.
func countLines(t *testing.T, root, file, text string) int {
	t.Helper()
	n := 0
	for _, line := range strings.Split(readFile(t, root, file), "\n") {
		if strings.Contains(line, text) {
			n++
		}
	}
	return n
}

// subtreeDraft is a draft term of c below Grand, which refHost's c does not hold.
const subtreeDraft = `{"id": "c1a5", "kind": "term", "name": "Hidden", "summary": "A draft below Grand.", "status": "draft", "parents": ["c1a1"]}` + "\n"

func TestReferenceSubtreeCountsTheBranchAndChangesReachOnARerun(t *testing.T) {
	a, _, c := refHost(t, ownRegister, nil)
	appendTo(t, c, "c.jsonl", subtreeDraft)
	out := run(t, a, "reference", "c.trm.grand", "--reach", "subtree")
	if !ok(out) || !strings.Contains(out, "the reference brings 3 terms\n") || !strings.Contains(out, "brings: c.trm.kid\n") || strings.Contains(out, "hidden") {
		t.Fatalf("subtree counts the term and the descendants in view, no foreign draft: %s", out)
	}
	if countLines(t, a, "a.jsonl", `"reach": "subtree"`) != 1 {
		t.Fatalf("one entry with reach subtree: %s", readFile(t, a, "a.jsonl"))
	}
	if out := run(t, a, "reference", "c.trm.grand"); !ok(out) || !strings.Contains(out, "brings 3 terms") || countLines(t, a, "a.jsonl", `"reach": "subtree"`) != 1 {
		t.Errorf("a rerun without --reach keeps the reach: %s", out)
	}
	out = run(t, a, "reference", "c.trm.grand", "--reach", "term")
	if !ok(out) || !strings.Contains(out, "the reference brings 1 term\n") || !strings.Contains(out, "changed ") {
		t.Fatalf("a rerun with another reach changes it: %s", out)
	}
	if countLines(t, a, "a.jsonl", "termref") != 1 || countLines(t, a, "a.jsonl", `"reach": "term"`) != 1 {
		t.Errorf("exactly one entry for the target, reach term: %s", readFile(t, a, "a.jsonl"))
	}
	if out := run(t, a, "reference", "c.trm.grand", "--reach", "subtree", "--dry-run"); !strings.Contains(out, "brings 3 terms") || countLines(t, a, "a.jsonl", `"reach": "subtree"`) != 0 {
		t.Errorf("a dry run counts and changes nothing: %s", out)
	}
}

func TestSubtreeReachFollowsTheOriginAndShowNamesTheBranch(t *testing.T) {
	a, _, c := refHost(t, ownRegister, nil)
	run(t, a, "reference", "c.trm.grand", "--reach", "subtree")
	id := termRefID(t, a, "a.jsonl", "c.trm.grand#c1a1")
	out := run(t, a, "show", "c.trm.grand")
	if !ok(out) || !strings.Contains(out, "via reference "+id+" (reach subtree)\n") || strings.Contains(out, "branch of") {
		t.Errorf("the reference to the term itself is named direct: %s", out)
	}
	out = run(t, a, "show", "Kid")
	if !ok(out) || !strings.Contains(out, "[referenced from c]") || !strings.Contains(out, "via reference "+id+" (reach subtree, branch of c.trm.grand#c1a1)\n") {
		t.Errorf("a reached descendant names the branch: %s", out)
	}
	if out := run(t, a, "show", "Secret"); ok(out) {
		t.Errorf("a foreign draft is not reached: %s", out)
	}
	before := readFile(t, a, "a.jsonl")
	appendTo(t, c, "c.jsonl", `{"id": "c1a6", "kind": "term", "name": "Newborn", "summary": "Added later.", "status": "approved", "parents": ["c1a3"]}`+"\n")
	out = run(t, a, "show", "Newborn", "--json")
	if !ok(out) || !strings.Contains(out, `"origin": "referenced"`) || !strings.Contains(out, `"via"`) || !strings.Contains(out, `"branch": true`) {
		t.Errorf("a child the origin adds is reached at once: %s", out)
	}
	if readFile(t, a, "a.jsonl") != before {
		t.Error("reaching the child changed the register of the referencing root")
	}
	if out := run(t, a, "show", "Kid", "--origin", "referenced"); !ok(out) {
		t.Errorf("a reached term is referenced for the origin filter: %s", out)
	}
}

func TestOwnTermsSitUnderADirectlyReferencedForeignTerm(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	run(t, a, "reference", "c.trm.grand", "--reach", "subtree")
	id := termRefID(t, a, "a.jsonl", "c.trm.grand#c1a1")
	before := readFile(t, a, "a.jsonl")
	out := run(t, a, "add", "--name", "Stray", "--summary", "Below a term only the subtree brings.", "--parent", "c.trm.kid")
	if ok(out) || !strings.Contains(out, "reference it first") || !strings.Contains(out, "subtree of reference "+id) || readFile(t, a, "a.jsonl") != before {
		t.Fatalf("a term seen only through the subtree is no parent: %s", out)
	}
	out = run(t, a, "add", "--name", "Lost", "--summary", "Below a term nobody references.", "--parent", "b.trm.alpha")
	if ok(out) || !strings.Contains(out, "does not reference it") || !strings.Contains(out, "reference it first") {
		t.Fatalf("an unreferenced foreign term is no parent: %s", out)
	}
	out = run(t, a, "add", "--name", "Child", "--summary", "Mine below Grand.", "--parent", "c.trm.grand")
	if !ok(out) {
		t.Fatalf("the foreign handle of a directly referenced term is a parent: %s", out)
	}
	if countLines(t, a, "a.jsonl", `"name": "Child"`) != 1 || countLines(t, a, "a.jsonl", `"parents": ["`+id+`"]`) != 1 {
		t.Errorf("the pointer goes to the term reference by ID: %s", readFile(t, a, "a.jsonl"))
	}
	if out := run(t, a, "show", "Child"); !strings.Contains(out, "parent: c.trm.grand#c1a1") {
		t.Errorf("show resolves the parent pointer: %s", out)
	}
}

func TestCollectionHoldsOwnChildrenAndReachedTermsOfAReference(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	run(t, a, "reference", "c.trm.grand", "--reach", "subtree")
	id := termRefID(t, a, "a.jsonl", "c.trm.grand#c1a1")
	run(t, a, "add", "--name", "Child", "--summary", "Mine below Grand.", "--parent", "c.trm.grand")
	run(t, a, "add", "--collection", "--name", "Wiring", "--summary", "A set.", "--member", id)
	out := run(t, a, "render", "Wiring")
	for _, want := range []string{"**Child**", "**Grand** _(c)_", "**Parent** _(c)_", "**Kid** _(c)_"} {
		if !strings.Contains(out, want) {
			t.Errorf("render lists %s: %s", want, out)
		}
	}
	if out := run(t, a, "show", "Kid"); !strings.Contains(out, "collection: a.col.wiring") {
		t.Errorf("a reached term shows the collection that holds it through the subtree: %s", out)
	}

	run(t, a, "add", "--collection", "--name", "Empty", "--summary", "Another set.")
	before := readFile(t, a, "a.jsonl")
	out = run(t, a, "assign", "Empty", "c.trm.grand", "--dry-run")
	for _, want := range []string{"joins: c.trm.grand#c1a1\n", "joins: c.trm.parent#c1a2\n", "joins: c.trm.kid#c1a3\n", "joins: a.trm.child\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("assign lists %s: %s", want, out)
		}
	}
	if readFile(t, a, "a.jsonl") != before {
		t.Error("a dry run changed the register file")
	}
	out = run(t, a, "assign", "Empty", "c.trm.kid")
	if ok(out) || !strings.Contains(out, "reference it first") {
		t.Errorf("a term reached only through the subtree cannot be assigned: %s", out)
	}
}

// crossHost lays out the roots a and b on one host. a includes b (and the scopes in extra); b's
// register may point back at a.
func crossHost(t *testing.T, aRegister, bRegister, extra string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"config/okf/config.toml": "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\n",
		"a/.okf.toml":            "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\ninclude = [\"b\"" + extra + "]\n",
		"a/a.jsonl":              aRegister,
		"b/.okf.toml":            "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\n",
		"b/b.jsonl":              bRegister,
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
	return filepath.Join(dir, "a")
}

const (
	crossTop = `{"id": "0001", "handle": "a.trm.top", "kind": "term", "name": "Top", "summary": "The top.", "status": "approved"}` + "\n"
	// b's Mid sits below a term reference to a's Top: Mid descends from Top.
	crossBelow = `{"id": "4444", "kind": "termref", "target": "a.trm.top#0001", "reach": "term"}
{"id": "b002", "handle": "b.trm.mid", "kind": "term", "name": "Mid", "summary": "Below Top.", "status": "approved", "parents": ["4444"]}
`
	midRef = `{"id": "0a0a", "kind": "termref", "target": "b.trm.mid#b002", "reach": "term"}` + "\n"
)

func TestSetRefusesAParentThatClosesACycleAcrossRegisters(t *testing.T) {
	a := crossHost(t, crossTop+midRef, crossBelow, "")
	before := readFile(t, a, "a.jsonl")
	for _, parent := range []string{"0a0a", "b.trm.mid"} {
		out := run(t, a, "set", "Top", "parents="+parent)
		if ok(out) || !strings.Contains(out, "would form a cycle") || readFile(t, a, "a.jsonl") != before {
			t.Errorf("parents=%s makes a cycle through b: %s", parent, out)
		}
	}
	// a parent that does not descend from Top is fine
	out := run(t, a, "add", "--name", "Other", "--summary", "Another.", "--status", "approved")
	if !ok(out) {
		t.Fatalf("add: %s", out)
	}
	if out := run(t, a, "set", "Other", "parents=b.trm.mid"); !ok(out) {
		t.Errorf("a parent below another term is allowed: %s", out)
	}
}

func TestWritesOverAnExistingCycleAcrossRegisters(t *testing.T) {
	a := crossHost(t, `{"id": "0001", "handle": "a.trm.top", "kind": "term", "name": "Top", "summary": "The top.", "status": "approved", "parents": ["0a0a"]}`+"\n"+midRef, crossBelow, "")
	before := readFile(t, a, "a.jsonl")
	if out := run(t, a, "add", "--name", "New", "--summary", "Beside the cycle."); !ok(out) || readFile(t, a, "a.jsonl") == before {
		t.Fatalf("a write that does not touch the cycle goes through: %s", out)
	}
	out := run(t, a, "validate", "data")
	if ok(out) || !strings.Contains(out, "terms of different registers are part of a loop of parent links: a.trm.top#0001 -> b.trm.mid#b002 -> a.trm.top#0001\n") ||
		!strings.Contains(out, "validate data: 1 error, 0 warnings") {
		t.Errorf("validate data reports the cycle once: %s", out)
	}
}

func TestHierarchyCheckNamesTheRegistersItCouldNotCheck(t *testing.T) {
	// ghost is included but the host maps no file for it; b's term reference points into q, which no one includes
	b := crossBelow + `{"id": "5555", "kind": "termref", "target": "q.trm.far#f001", "reach": "term"}` + "\n" +
		`{"id": "b003", "kind": "term", "name": "Deep", "summary": "Below q.", "status": "approved", "parents": ["5555"]}` + "\n"
	a := crossHost(t, crossTop+midRef+`{"id": "0a0b", "kind": "termref", "target": "b.trm.deep#b003", "reach": "term"}`+"\n", b, `, "ghost"`)
	out := run(t, a, "set", "Top", "parents=0a0b")
	if !ok(out) || !strings.Contains(out, "skip register 'ghost'") || !strings.Contains(out, "hierarchy: register 'q' not checked") {
		t.Errorf("set names the included register without mapping and the one a reference leads into: %s", out)
	}
	out = run(t, a, "validate", "data")
	if !strings.Contains(out, "skip register 'ghost'") || !strings.Contains(out, "hierarchy: register 'q' not checked") {
		t.Errorf("validate data names them too: %s", out)
	}
}

func TestSetChecksCyclesAcrossEveryPublishedRegisterAtAKCRoot(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"config/okf/config.toml": "",
		"kc/.okf.toml":           "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\n\n[register.copies]\nb = \"pub/b.jsonl\"\n",
		"kc/a.jsonl":             crossTop + midRef,
		"kc/pub/b.jsonl":         crossBelow,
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
	kc := filepath.Join(dir, "kc")
	if out := run(t, kc, "set", "Top", "parents=0a0a"); ok(out) || !strings.Contains(out, "would form a cycle") {
		t.Errorf("the published register b closes the cycle: %s", out)
	}
}

func TestExportAndShowOmitAParentThatIsAForeignDraft(t *testing.T) {
	a, _, _ := refHost(t, `{"id": "0a01", "kind": "termref", "target": "b.trm.beta#2222", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}
{"id": "0b01", "kind": "term", "name": "Kid", "summary": "Below both.", "status": "draft", "parents": ["0a01", "0a02"]}
`, nil)
	out := run(t, a, "export")
	if !ok(out) || strings.Contains(out, "- parent: b.trm.beta") || !strings.Contains(out, "- parent: b.trm.alpha#1111\n") {
		t.Errorf("export omits the parent line of the foreign draft and keeps the other: %s", out)
	}
	out = run(t, a, "export", "--json")
	if strings.Contains(out, "b.trm.beta#2222\"]") || !strings.Contains(out, `"parents": ["b.trm.alpha#1111"]`) {
		t.Errorf("export --json omits the foreign draft parent: %s", out)
	}
	out = run(t, a, "show", "Kid")
	if !ok(out) || strings.Contains(out, "beta") || !strings.Contains(out, "parent: b.trm.alpha#1111") {
		t.Errorf("show omits it too: %s", out)
	}
	if !strings.Contains(readFile(t, a, "a.jsonl"), `"parents": ["0a01", "0a02"]`) {
		t.Error("the register keeps both pointers: only the views leave the draft out")
	}
}

// A collection that holds only the reference to Grand (reach subtree) still brings an own child
// of a term below Grand that the register references directly: the child hangs below the
// reference to Kid, which the subtree of Grand reaches.
func TestSubtreeReferenceBringsOwnChildrenOfADirectlyReferencedDescendant(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	run(t, a, "reference", "c.trm.grand", "--reach", "subtree")
	grand := termRefID(t, a, "a.jsonl", "c.trm.grand#c1a1")
	run(t, a, "reference", "c.trm.kid")
	if out := run(t, a, "add", "--name", "Child", "--summary", "Mine below Kid.", "--parent", "c.trm.kid"); !ok(out) {
		t.Fatalf("add: %s", out)
	}
	run(t, a, "add", "--collection", "--name", "Wiring", "--summary", "Only Grand.", "--member", grand)
	out := run(t, a, "render", "Wiring")
	if !ok(out) || !strings.Contains(out, "**Child**") || !strings.Contains(out, "**Kid** _(c)_") {
		t.Errorf("render lists the own child below the referenced descendant: %s", out)
	}
	if out := run(t, a, "show", "Child"); !strings.Contains(out, "collection: a.col.wiring") {
		t.Errorf("show names the collection that holds the child: %s", out)
	}
}

// A foreign term shows its parents as the own register sees them: a parent that is a draft of its
// register stays out, even though the parent is a term and no reference.
func TestShowLeavesOutAForeignDraftParentOfAForeignTerm(t *testing.T) {
	a, _, c := refHost(t, ownRegister, nil)
	run(t, a, "reference", "c.trm.kid")
	if out := run(t, a, "show", "Kid"); !strings.Contains(out, "  parent: c.trm.parent\n") {
		t.Fatalf("an approved parent is shown: %s", out)
	}
	draft := strings.Replace(readFile(t, c, "c.jsonl"), `"summary": "Middle.", "status": "approved"`, `"summary": "Middle.", "status": "draft"`, 1)
	if err := os.WriteFile(filepath.Join(c, "c.jsonl"), []byte(draft), 0o644); err != nil {
		t.Fatal(err)
	}
	out := run(t, a, "show", "Kid")
	if !ok(out) || strings.Contains(out, "c.trm.parent") {
		t.Errorf("the draft parent is not printed: %s", out)
	}
	if out := run(t, a, "show", "Kid", "--json"); strings.Contains(out, "c.trm.parent") || !strings.Contains(out, `"parents": []`) {
		t.Errorf("nor in --json: %s", out)
	}
}

// A parent entry that is a reference chain back to the term itself closes a cycle at once.
func TestSetRefusesAParentThatLeadsBackToTheTermItself(t *testing.T) {
	a := crossHost(t, crossTop+`{"id": "0a0a", "kind": "termref", "target": "b#4444", "reach": "term"}`+"\n",
		`{"id": "4444", "kind": "termref", "target": "a#0001", "reach": "term"}`+"\n", "")
	before := readFile(t, a, "a.jsonl")
	if out := run(t, a, "set", "Top", "parents=0a0a"); ok(out) || !strings.Contains(out, "would form a cycle") || readFile(t, a, "a.jsonl") != before {
		t.Errorf("Top cannot sit below a reference that names Top: %s", out)
	}
}

// When the other registers cannot be opened at all, validate data keeps the findings of the own
// register and adds one error finding that names why the other registers were not opened.
func TestValidateDataKeepsOwnFindingsWhenTheSetCannotBeOpened(t *testing.T) {
	own := `{"id": "0001", "handle": "a.trm.x", "kind": "term", "name": "X", "summary": "S.", "status": "draft", "parents": ["0002"]}
{"id": "0002", "handle": "a.trm.y", "kind": "term", "name": "Y", "summary": "S.", "status": "draft", "parents": ["0001"]}
`
	a := crossHost(t, own, "", ", 7")
	out := run(t, a, "validate", "data")
	if !strings.Contains(out, "exit: 4\n") || !strings.Contains(out, "is part of a loop of parent links: a.trm.x -> a.trm.y -> a.trm.x") ||
		strings.Count(out, "could not be opened") != 1 || !strings.Contains(out, "include entry 7 in .okf.toml has no valid scope name") {
		t.Errorf("own cycle reported, one error finding names why the other registers were not opened: %s", out)
	}
}

func TestAddCollectionTakesAForeignHandleLikeAssign(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	run(t, a, "reference", "c.trm.grand")
	id := termRefID(t, a, "a.jsonl", "c.trm.grand#c1a1")
	out := run(t, a, "add", "--collection", "--name", "Wiring", "--summary", "S.", "--member", "c.trm.kid")
	if ok(out) || !strings.Contains(out, "reference it first") {
		t.Errorf("a term the register does not reference is no member: %s", out)
	}
	out = run(t, a, "add", "--collection", "--name", "Wiring", "--summary", "S.", "--member", "c.trm.grand")
	if !ok(out) || countLines(t, a, "a.jsonl", `"members": ["`+id+`"]`) != 1 {
		t.Errorf("the foreign handle of a referenced term stores the reference ID: %s", out)
	}
}

// Only a term reference has a reach: the entry that brings a referenced collection names the
// collection reference without one.
func TestShowOfAReferencedCollectionNamesTheReferenceWithoutReach(t *testing.T) {
	a, b, _ := refHost(t, ownRegister+`{"id": "0a0c", "kind": "colref", "name": "Shared", "target": "b.col.shared#b0c0"}`+"\n", nil)
	appendTo(t, b, "b.jsonl", `{"id": "b0c0", "kind": "collection", "name": "Shared", "summary": "A set of b.", "form": "list", "members": ["1111"]}`+"\n")
	out := run(t, a, "show", "b.col.shared")
	if !ok(out) || !strings.Contains(out, "via collection reference 0a0c\n") || strings.Contains(out, "reach") {
		t.Errorf("text names the collection reference, no reach: %s", out)
	}
	out = run(t, a, "show", "b.col.shared", "--json")
	if !ok(out) || !strings.Contains(out, `"via": {"reference": "0a0c", "branch": false}`) || strings.Contains(out, "reach") {
		t.Errorf("--json has via without reach: %s", out)
	}
}
