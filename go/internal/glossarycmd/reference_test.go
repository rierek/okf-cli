package glossarycmd_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// refHost lays out three roots on one host: `a` (the root under test, includes b and c), `b` and
// `c`, each with its own register. The user config maps the scopes; XDG_CONFIG_HOME points at it.
// aRegister is the register of a; the other two are fixed.
func refHost(t *testing.T, aRegister string, docs map[string]string) (a, b, c string) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"config/okf/config.toml": "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\nc = \"../../c/c.jsonl\"\n",
		"a/.okf.toml":            "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\ninclude = [\"b\", \"c\"]\n",
		"b/.okf.toml":            "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\n",
		"c/.okf.toml":            "[register]\nscope = \"c\"\nfile = \"c.jsonl\"\n",
		"a/a.jsonl":              aRegister,
		"b/b.jsonl": `{"id": "1111", "kind": "term", "name": "Alpha", "summary": "First letter.", "status": "approved"}
{"id": "2222", "kind": "term", "name": "Beta", "summary": "A draft of b.", "status": "draft"}
{"id": "3333", "kind": "termref", "target": "c.trm.gamma#c001", "reach": "term"}
{"id": "9001", "kind": "term", "name": "Dup", "summary": "Same ID in b.", "status": "approved"}
{"id": "b0c1", "kind": "term", "name": "Bchild", "summary": "Child of a term b references.", "status": "approved", "parents": ["3333"]}
`,
		"c/c.jsonl": `{"id": "9001", "kind": "term", "name": "Dup two", "summary": "Same ID in c.", "status": "approved"}
{"id": "c001", "kind": "term", "name": "Gamma", "summary": "Third letter.", "status": "approved"}
{"id": "c1a1", "kind": "term", "name": "Grand", "summary": "Top.", "status": "approved"}
{"id": "c1a2", "kind": "term", "name": "Parent", "summary": "Middle.", "status": "approved", "parents": ["c1a1"]}
{"id": "c1a3", "kind": "term", "name": "Kid", "summary": "Bottom.", "status": "approved", "parents": ["c1a2"]}
{"id": "c1a4", "kind": "term", "name": "Secret", "summary": "Not yet.", "status": "draft"}
`,
	}
	for name, text := range docs {
		files["a/"+name] = text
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
	return filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
}

const ownRegister = `{"id": "0001", "kind": "term", "name": "Own", "summary": "Mine.", "status": "approved"}
{"id": "9001", "kind": "term", "name": "Mine", "summary": "Same ID in a.", "status": "approved"}
`

// ownAlpha is an own term that shares its name with the term b holds.
const ownAlpha = `{"id": "0002", "kind": "term", "name": "Alpha", "summary": "Own alpha.", "status": "approved"}` + "\n"

func appendTo(t *testing.T, root, file, text string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(root, file), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func ok(out string) bool { return strings.Contains(out, "exit: 0\n") }

func TestReferenceAddsOneBareEntryAndIsIdempotent(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	out := run(t, a, "reference", "b.trm.alpha")
	if !ok(out) || !strings.Contains(out, "the reference brings 1 term\n") || !strings.Contains(out, "added ") {
		t.Fatalf("first run adds and counts: %s", out)
	}
	line := ""
	for _, l := range strings.Split(readFile(t, a, "a.jsonl"), "\n") {
		if strings.Contains(l, "termref") {
			line = l
		}
	}
	if !strings.Contains(line, `"kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"`) || strings.Contains(line, "summary") {
		t.Errorf("the entry holds id, kind, target and reach only: %q", line)
	}
	before := readFile(t, a, "a.jsonl")
	out = run(t, a, "reference", "b#1111")
	if !ok(out) || !strings.Contains(out, "the reference brings 1 term\n") || readFile(t, a, "a.jsonl") != before {
		t.Errorf("a repeat exits 0, counts and leaves the file: %s", out)
	}
}

func TestReferenceByBareIDAndAmbiguity(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	if out := run(t, a, "reference", "1111"); !ok(out) || !strings.Contains(readFile(t, a, "a.jsonl"), `"target": "b.trm.alpha#1111"`) {
		t.Errorf("an ID that one register holds is referenced: %s", out)
	}
	before := readFile(t, a, "a.jsonl")
	out := run(t, a, "reference", "9001")
	if ok(out) || readFile(t, a, "a.jsonl") != before {
		t.Fatalf("an ID of several registers is refused and writes nothing: %s", out)
	}
	for _, hit := range []string{"a.trm.mine#9001", "b.trm.dup#9001", "c.trm.dup-two#9001"} {
		if !strings.Contains(out, hit) {
			t.Errorf("every hit is listed, missing %s: %s", hit, out)
		}
	}
}

func TestReferenceRefusals(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	for name, target := range map[string]string{"own term": "a.trm.own", "foreign draft": "b.trm.beta", "nothing": "Nope"} {
		before := readFile(t, a, "a.jsonl")
		if out := run(t, a, "reference", target); ok(out) || readFile(t, a, "a.jsonl") != before {
			t.Errorf("%s is refused: %s", name, out)
		}
	}
}

func TestReferenceJSONIsThePlan(t *testing.T) {
	a, _, _ := refHost(t, ownRegister, nil)
	env := envelopeOf(t, run(t, a, "reference", "b.trm.alpha", "--dry-run", "--json"))
	plan := env["data"].(map[string]any)
	change := plan["changes"].([]any)[0].(map[string]any)
	entry := change["entry"].(map[string]any)
	if plan["verb"] != "reference" || plan["applied"] != false || change["op"] != "add" || entry["target"] != "b.trm.alpha#1111" ||
		entry["reach"] != "term" || len(plan["terms"].([]any)) != 1 {
		t.Errorf("the envelope holds the plan: %v", env)
	}
	if strings.Contains(readFile(t, a, "a.jsonl"), "termref") {
		t.Error("a dry run writes nothing")
	}
}

func TestSetRefusesAmbiguousIDAndReferencedTerm(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a0a", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}`+"\n", nil)
	before := readFile(t, a, "a.jsonl")
	out := run(t, a, "set", "9001", "summary=Changed.")
	if ok(out) || !strings.Contains(out, "a.trm.mine#9001") || !strings.Contains(out, "b.trm.dup#9001") || !strings.Contains(out, "c.trm.dup-two#9001") {
		t.Errorf("set on an ID of several registers lists every hit: %s", out)
	}
	if out := run(t, a, "set", "Alpha", "summary=Mine now."); ok(out) || !strings.Contains(out, "register b") {
		t.Errorf("set on a referenced term names the origin register: %s", out)
	}
	if readFile(t, a, "a.jsonl") != before {
		t.Error("refusals write nothing")
	}
	if out := run(t, a, "set", "Own", "summary=Still works."); !ok(out) {
		t.Errorf("an own term stays settable: %s", out)
	}
}

func TestShowFollowsTheOriginWithoutCopy(t *testing.T) {
	a, b, _ := refHost(t, ownRegister+`{"id": "0a0a", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}`+"\n", nil)
	before := readFile(t, a, "a.jsonl")
	if out := run(t, b, "set", "Alpha", "summary=Changed in the origin."); !ok(out) {
		t.Fatal(out)
	}
	if out := run(t, a, "show", "Alpha"); !strings.Contains(out, "Changed in the origin.") || !strings.Contains(out, "[referenced from b]") {
		t.Errorf("the referencing root shows the new summary: %s", out)
	}
	if readFile(t, a, "a.jsonl") != before {
		t.Error("the register of the referencing root did not change")
	}
}

func TestShowNamesTheOriginThroughAChain(t *testing.T) {
	// a references the termref 3333 of b, which references Gamma of c
	a, _, _ := refHost(t, ownRegister+`{"id": "0a0a", "kind": "termref", "target": "b#3333", "reach": "term"}`+"\n", nil)
	out := run(t, a, "show", "Gamma")
	if !ok(out) || !strings.Contains(out, "c.trm.gamma#c001  term  [referenced from c]") || strings.Contains(out, "b.trm") {
		t.Errorf("the origin is c, not the middle register: %s", out)
	}
}

func TestShowOriginFilters(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+ownAlpha+`{"id": "0a0a", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}`+"\n", nil)
	all := run(t, a, "show", "Alpha")
	if !ok(all) || !strings.Contains(all, "2 hits:") || !strings.Contains(all, "a.trm.alpha#0002  term  [own]") ||
		!strings.Contains(all, "b.trm.alpha#1111  term  [referenced from b]") {
		t.Errorf("without a filter own and referenced stand in one list, the referenced one with its origin: %s", all)
	}
	ref := run(t, a, "show", "Alpha", "--origin", "referenced")
	if !ok(ref) || !strings.Contains(ref, "b.trm.alpha#1111  term  [referenced from b]") || strings.Contains(ref, "[own]") {
		t.Errorf("referenced lists only the referenced term: %s", ref)
	}
	own := run(t, a, "show", "Alpha", "--origin", "own")
	if !ok(own) || !strings.Contains(own, "a.trm.alpha#0002  term  [own]") || strings.Contains(own, "b.trm") {
		t.Errorf("own lists no referenced term: %s", own)
	}
	if out := run(t, a, "show", "9001", "--origin", "own"); !ok(out) || strings.Contains(out, "b.trm") || !strings.Contains(out, "a.trm.mine#9001") {
		t.Errorf("own keeps the own hit of a shared ID: %s", out)
	}
	if out := run(t, a, "show", "Gamma"); ok(out) {
		t.Errorf("an unreferenced term of an included register is not found: %s", out)
	}
}

func TestShowOriginFilterThatEmptiesTheListSaysSo(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a0a", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}`+"\n", nil)
	out := run(t, a, "show", "Alpha", "--origin", "own")
	if ok(out) || !strings.Contains(out, "filtered out") {
		t.Errorf("the hits exist, so the message says they are filtered: %s", out)
	}
	if out := run(t, a, "show", "Nothing", "--origin", "own"); strings.Contains(out, "filtered out") {
		t.Errorf("no hit at all is no filter matter: %s", out)
	}
}

func TestForeignDraftIsInvisibleUntilApproved(t *testing.T) {
	const doc = "# Doc\n\n<!-- okf:glossary a.col.shared -->\n<!-- /okf:glossary -->\n"
	a, _, c := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "c.trm.grand#c1a1", "reach": "term"}
{"id": "0a04", "kind": "termref", "target": "c.trm.secret#c1a4", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a01", "0a04"], "form": "list"}
`, map[string]string{"doc.md": doc})
	if out := run(t, a, "show", "Secret"); ok(out) {
		t.Errorf("show hides the draft: %s", out)
	}
	if out := stdoutOf(run(t, a, "render", "a.col.shared")); strings.Contains(out, "Secret") || !strings.Contains(out, "Grand") {
		t.Errorf("render omits the draft and keeps the rest: %s", out)
	}
	run(t, a, "update")
	updated := readFile(t, a, "doc.md")
	if strings.Contains(updated, "Secret") || !strings.Contains(updated, "Grand") {
		t.Errorf("update leaves the draft out: %s", updated)
	}
	// a new draft under the referenced parent changes nothing in a, though a already points at it
	if out := run(t, c, "add", "--name", "Newcomer", "--summary", "Fresh.", "--parent", "Grand"); !ok(out) {
		t.Fatal(out)
	}
	id := regexp.MustCompile(`"id": "([0-9a-f]{4})", "handle": "c.trm.newcomer"`).FindStringSubmatch(readFile(t, c, "c.jsonl"))
	if id == nil {
		t.Fatal("the origin holds no Newcomer")
	}
	appendTo(t, a, "a.jsonl", `{"id": "0a05", "kind": "termref", "target": "c.trm.newcomer#`+id[1]+`", "reach": "term"}`+"\n")
	run(t, a, "update")
	if readFile(t, a, "doc.md") != updated {
		t.Errorf("a draft added in the origin leaves the document of a as it was: %s", readFile(t, a, "doc.md"))
	}
	if out := run(t, a, "show", "Newcomer"); ok(out) {
		t.Errorf("show hides the new draft: %s", out)
	}
	if out := run(t, c, "set", "Newcomer", "status=approved"); !ok(out) {
		t.Fatal(out)
	}
	run(t, a, "update")
	if !strings.Contains(readFile(t, a, "doc.md"), "Newcomer") || strings.Contains(readFile(t, a, "doc.md"), "Secret") {
		t.Errorf("approval adds the term below the referenced parent: %s", readFile(t, a, "doc.md"))
	}
	// approval publishes the term
	if out := run(t, c, "set", "Secret", "status=approved"); !ok(out) {
		t.Fatal(out)
	}
	if out := run(t, a, "show", "Secret"); !ok(out) || !strings.Contains(out, "c.trm.secret#c1a4  term  [referenced from c]") {
		t.Errorf("show lists the approved term: %s", out)
	}
	run(t, a, "update")
	if !strings.Contains(readFile(t, a, "doc.md"), "Secret") {
		t.Errorf("update adds the approved term: %s", readFile(t, a, "doc.md"))
	}
}

func TestReachTermFollowsOnlyUnbrokenReferencedChains(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "c.trm.grand#c1a1", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a01"], "form": "list"}
`, nil)
	if out := run(t, a, "reference", "c.trm.kid"); !ok(out) {
		t.Fatal(out)
	}
	if out := stdoutOf(run(t, a, "render", "a.col.shared")); !strings.Contains(out, "Grand") || strings.Contains(out, "Kid") {
		t.Errorf("a grandchild below an unreferenced child stays out: %s", out)
	}
	out := run(t, a, "reference", "c.trm.parent")
	if !ok(out) || !strings.Contains(out, "the reference brings 2 terms") {
		t.Errorf("the reference counts the referenced child it now carries: %s", out)
	}
	if out := stdoutOf(run(t, a, "render", "a.col.shared")); !strings.Contains(out, "Kid") || !strings.Contains(out, "Parent") {
		t.Errorf("with the child referenced as well the grandchild appears: %s", out)
	}
}

func TestDraftInTheMiddleOfAChainBreaksIt(t *testing.T) {
	a, _, c := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "c.trm.grand#c1a1", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c#d001", "reach": "term"}
{"id": "0a03", "kind": "termref", "target": "c#d002", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a01"], "form": "list"}
{"id": "1c02", "kind": "collection", "name": "Direct", "summary": "D.", "members": ["0a02"], "form": "list"}
`, nil)
	appendTo(t, c, "c.jsonl", `{"id": "d001", "kind": "term", "name": "Mid", "summary": "Not yet.", "status": "draft", "parents": ["c1a1"]}
{"id": "d002", "kind": "term", "name": "Leaf", "summary": "Below the draft.", "status": "approved", "parents": ["d001"]}
`)
	if out := stdoutOf(run(t, a, "render", "a.col.shared")); !strings.Contains(out, "Grand") || strings.Contains(out, "Mid") || strings.Contains(out, "Leaf") {
		t.Errorf("a draft in the chain brings neither itself nor what hangs below it: %s", out)
	}
	if out := stdoutOf(run(t, a, "render", "a.col.direct")); strings.Contains(out, "Mid") || strings.Contains(out, "Leaf") {
		t.Errorf("a draft as a direct member brings neither itself nor what hangs below it: %s", out)
	}
	if out := run(t, a, "reference", "c.trm.grand"); !strings.Contains(out, "the reference brings 1 term\n") {
		t.Errorf("the count leaves out the draft child: %s", out)
	}
	if out := run(t, c, "set", "Mid", "status=approved"); !ok(out) {
		t.Fatal(out)
	}
	if out := stdoutOf(run(t, a, "render", "a.col.shared")); !strings.Contains(out, "Mid") || !strings.Contains(out, "Leaf") {
		t.Errorf("approved, the chain is whole: %s", out)
	}
}

// Bchild hangs below the term reference 3333 of b, which points at Gamma: the referenced child of
// Gamma is found through the reference, not through a term of b.
func TestChainChildOfAReferenceInTheOrigin(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "c.trm.gamma#c001", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "b.trm.bchild#b0c1", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a01"], "form": "list"}
`, nil)
	if out := stdoutOf(run(t, a, "render", "a.col.shared")); !strings.Contains(out, "Gamma") || !strings.Contains(out, "Bchild") {
		t.Errorf("a child whose parent is a reference to the term counts: %s", out)
	}
}

func TestShowListsTheCollectionThatHoldsAChainTerm(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "c.trm.grand#c1a1", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c.trm.parent#c1a2", "reach": "term"}
{"id": "0a03", "kind": "termref", "target": "c.trm.kid#c1a3", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a01"], "form": "list"}
`, nil)
	if out := run(t, a, "show", "Kid"); !strings.Contains(out, "collection: a.col.shared") {
		t.Errorf("a collection holds the term through the unbroken chain: %s", out)
	}
}

func TestSetRefusesAnOwnTermReferenceNamingTheOrigin(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a0a", "kind": "termref", "target": "b#3333", "reach": "term"}`+"\n", nil)
	before := readFile(t, a, "a.jsonl")
	out := run(t, a, "set", "0a0a", "summary=X")
	if ok(out) || !strings.Contains(out, "c.trm.gamma#c001 of register c") || readFile(t, a, "a.jsonl") != before {
		t.Errorf("the origin behind the chain is named: %s", out)
	}
	if out := run(t, a, "set", "1111", "summary=X"); ok(out) || !strings.Contains(out, "term of another register, b") {
		t.Errorf("an unreferenced foreign term is named as a term of another register: %s", out)
	}
}

func TestShowPrefersTheDirectReference(t *testing.T) {
	// a references Gamma directly and through b's reference: the direct entry is the one named
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "b#3333", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c.trm.gamma#c001", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a02"], "form": "list"}
`, nil)
	if out := run(t, a, "show", "Gamma"); !strings.Contains(out, "collection: a.col.shared") {
		t.Errorf("the collection that holds the direct reference lists the term: %s", out)
	}
	before := readFile(t, a, "a.jsonl")
	if out := run(t, a, "reference", "c.trm.gamma"); !ok(out) || readFile(t, a, "a.jsonl") != before {
		t.Errorf("the direct reference exists, so a repeat adds nothing: %s", out)
	}
	if out := run(t, a, "reference", "c.trm.grand"); !ok(out) {
		t.Fatal(out)
	}
}

func TestAssignCountsTermsThroughReferencedChains(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "c.trm.grand#c1a1", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c.trm.parent#c1a2", "reach": "term"}
{"id": "0a03", "kind": "termref", "target": "c.trm.kid#c1a3", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": [], "form": "list"}
`, nil)
	out := run(t, a, "assign", "Shared", "0a01", "--dry-run")
	for _, want := range []string{"joins: c.trm.grand#c1a1", "joins: c.trm.parent#c1a2", "joins: c.trm.kid#c1a3"} {
		if !ok(out) || !strings.Contains(out, want) {
			t.Errorf("assign counts the chain like render, missing %q: %s", want, out)
		}
	}
}

// Two own references reach Gamma, one through b's reference, one direct; the collection holds the
// first. show and render must agree that the collection holds Gamma.
func TestShowListsTheCollectionOfAnyReferenceToTheTerm(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "b#3333", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c.trm.gamma#c001", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a01"], "form": "list"}
`, nil)
	if out := stdoutOf(run(t, a, "render", "a.col.shared")); !strings.Contains(out, "Gamma") {
		t.Fatalf("render lists Gamma: %s", out)
	}
	if out := run(t, a, "show", "Gamma"); !strings.Contains(out, "collection: a.col.shared") {
		t.Errorf("show lists the collection that holds the chain reference: %s", out)
	}
}

// An own term below the reference Parent is held by the collection that holds Grand, because the
// chain Grand, Parent is unbroken.
func TestShowListsTheCollectionOfAnOwnTermBelowAChainTerm(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "c.trm.grand#c1a1", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c.trm.parent#c1a2", "reach": "term"}
{"id": "0a03", "kind": "term", "name": "Mychild", "summary": "Mine.", "status": "approved", "parents": ["0a02"]}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a01"], "form": "list"}
`, nil)
	if out := run(t, a, "show", "Mychild"); !strings.Contains(out, "collection: a.col.shared") {
		t.Errorf("the own term is held through the chain: %s", out)
	}
}

func TestAssignCountsLikeRender(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "b#3333", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c.trm.gamma#c001", "reach": "term"}
{"id": "0a04", "kind": "termref", "target": "c.trm.secret#c1a4", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Viab", "summary": "V.", "members": ["0a01"], "form": "list"}
`, nil)
	out := run(t, a, "assign", "Viab", "0a02", "--dry-run")
	if !ok(out) || strings.Contains(out, "joins:") || !strings.Contains(out, "no term joins") {
		t.Errorf("Gamma is shown already through 0a01, so the second reference brings nothing: %s", out)
	}
	out = run(t, a, "assign", "Viab", "0a04", "--dry-run")
	if !ok(out) || strings.Contains(out, "joins:") || !strings.Contains(out, "no term joins") {
		t.Errorf("a foreign draft is shown nowhere, so it joins nothing: %s", out)
	}
	if out := run(t, a, "unassign", "Viab", "0a01", "--dry-run"); !strings.Contains(out, "leaves: c.trm.gamma#c001") {
		t.Errorf("unassign lists the origin term that leaves: %s", out)
	}
}

func TestOriginOwnKeepsAnOwnTombstoneAndDropsAForeignOne(t *testing.T) {
	a, _, c := refHost(t, ownRegister+`{"id": "dead", "kind": "removed"}`+"\n", nil)
	appendTo(t, c, "c.jsonl", `{"id": "dead", "kind": "removed"}`+"\n")
	both := run(t, a, "show", "dead", "--available")
	if !strings.Contains(both, "a:dead  removed") || !strings.Contains(both, "c:dead  removed") {
		t.Fatalf("without a filter both tombstones are reported: %s", both)
	}
	own := run(t, a, "show", "dead", "--available", "--origin", "own")
	if !ok(own) || !strings.Contains(own, "a:dead  removed") || strings.Contains(own, "c:dead") {
		t.Errorf("own keeps the own tombstone only: %s", own)
	}
	if out := run(t, a, "show", "dead", "--available", "--origin", "referenced"); ok(out) || strings.Contains(out, "removed (tombstone)") {
		t.Errorf("referenced reports no tombstone: %s", out)
	}
}

func TestAssignListsATermReachedByTwoReferencesOnce(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "b#3333", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c.trm.gamma#c001", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Viab", "summary": "V.", "members": [], "form": "list"}
{"id": "1c02", "kind": "collection", "name": "Pair", "summary": "P.", "members": ["0a01", "0a02"], "form": "list"}
`, nil)
	if out := run(t, a, "assign", "Viab", "Pair", "--dry-run"); strings.Count(out, "joins: c.trm.gamma#c001") != 1 {
		t.Errorf("one origin term joins once: %s", out)
	}
}

func TestShowListsEachCollectionOnceWhenSeveralReferencesAreHeld(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a01", "kind": "termref", "target": "b#3333", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "c.trm.gamma#c001", "reach": "term"}
{"id": "1c01", "kind": "collection", "name": "Shared", "summary": "S.", "members": ["0a01"], "form": "list"}
{"id": "1c02", "kind": "collection", "name": "Other", "summary": "O.", "members": ["0a02"], "form": "list"}
{"id": "1c03", "kind": "collection", "name": "Both", "summary": "B.", "members": ["0a01", "0a02"], "form": "list"}
`, nil)
	out := run(t, a, "show", "Gamma")
	for _, col := range []string{"a.col.shared", "a.col.other", "a.col.both"} {
		if strings.Count(out, "collection: "+col+"\n") != 1 {
			t.Errorf("%s is listed exactly once: %s", col, out)
		}
	}
}
