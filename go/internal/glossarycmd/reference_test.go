package glossarycmd_test

import (
	"os"
	"path/filepath"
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
	if out := run(t, a, "show", "Alpha"); !strings.Contains(out, "Changed in the origin.") || !strings.Contains(out, "[referenced]") {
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
	if !ok(out) || !strings.Contains(out, "c.trm.gamma#c001  term  [referenced]") || strings.Contains(out, "b.trm") {
		t.Errorf("the origin is c, not the middle register: %s", out)
	}
}

func TestShowOriginFilters(t *testing.T) {
	a, _, _ := refHost(t, ownRegister+`{"id": "0a0a", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}`+"\n", nil)
	// the ID 9001 is own in a; Alpha is referenced; the unreferenced Gamma needs --available
	all := run(t, a, "show", "9001")
	if !strings.Contains(all, "a.trm.mine#9001  term  [own]") || !strings.Contains(all, "b.trm.dup#9001  term  [available]") {
		t.Fatalf("all lists own and foreign: %s", all)
	}
	if out := run(t, a, "show", "Alpha", "--origin", "referenced"); !ok(out) || !strings.Contains(out, "b.trm.alpha#1111  term  [referenced]") {
		t.Errorf("referenced lists the referenced term: %s", out)
	}
	if out := run(t, a, "show", "Alpha", "--origin", "own"); ok(out) || strings.Contains(out, "b.trm.alpha") {
		t.Errorf("own lists no referenced term: %s", out)
	}
	own := run(t, a, "show", "9001", "--origin", "own")
	if !ok(own) || strings.Contains(own, "b.trm") || !strings.Contains(own, "a.trm.mine#9001") {
		t.Errorf("own keeps the own hit: %s", own)
	}
	if out := run(t, a, "show", "Gamma"); ok(out) {
		t.Errorf("an unreferenced term of an included register is not found: %s", out)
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
	// a new draft under the referenced parent changes nothing in a
	if out := run(t, c, "add", "--name", "Newcomer", "--summary", "Fresh.", "--parent", "Grand"); !ok(out) {
		t.Fatal(out)
	}
	run(t, a, "update")
	if readFile(t, a, "doc.md") != updated {
		t.Error("a draft added in the origin leaves the document of a as it was")
	}
	// approval publishes the term
	if out := run(t, c, "set", "Secret", "status=approved"); !ok(out) {
		t.Fatal(out)
	}
	if out := run(t, a, "show", "Secret"); !ok(out) || !strings.Contains(out, "c.trm.secret#c1a4  term  [referenced]") {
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
