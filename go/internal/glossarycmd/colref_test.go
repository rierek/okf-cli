package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// colHost lays out two roots on one host, `a` and `b`, that include each other. b holds the
// collection Core with Alpha, the draft Hidden and Delta below Alpha; a holds the register given.
func colHost(t *testing.T, aRegister, bExtra string, docs map[string]string) (a, b string) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"config/okf/config.toml": "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\n",
		"a/.okf.toml":            "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\ninclude = [\"b\"]\n",
		"b/.okf.toml":            "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\ninclude = [\"a\"]\n",
		"a/a.jsonl":              aRegister,
		"b/b.jsonl": `{"id": "1111", "kind": "term", "name": "Alpha", "summary": "First letter.", "status": "approved"}
{"id": "1112", "kind": "term", "name": "Delta", "summary": "Below Alpha.", "status": "approved", "parents": ["1111"]}
{"id": "2222", "kind": "term", "name": "Hidden", "summary": "A draft of b.", "status": "draft"}
{"id": "5001", "kind": "collection", "name": "Core", "summary": "The core.", "members": ["1111", "2222"], "form": "list"}
` + bExtra,
	}
	for name, text := range docs {
		files["a/"+name] = text
	}
	writeHost(t, dir, files)
	return filepath.Join(dir, "a"), filepath.Join(dir, "b")
}

// writeHost writes the files of a host layout under dir and points the user config at it.
func writeHost(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
}

const aOwn = `{"id": "0001", "kind": "term", "name": "Own", "summary": "Mine.", "status": "approved"}` + "\n"

func lineOf(t *testing.T, root, file, needle string) string {
	t.Helper()
	for _, l := range strings.Split(readFile(t, root, file), "\n") {
		if strings.Contains(l, needle) {
			return l
		}
	}
	return ""
}

func TestReferenceToACollectionCreatesANamedEntry(t *testing.T) {
	a, _ := colHost(t, aOwn, "", nil)
	out := run(t, a, "reference", "b.col.core", "--name", "core-terms")
	if !ok(out) || !strings.Contains(out, "  colref\n") || !strings.Contains(out, "the reference brings 2 terms\n") {
		t.Fatalf("first run adds the collection reference and counts: %s", out)
	}
	line := lineOf(t, a, "a.jsonl", `"colref"`)
	for _, want := range []string{`"handle": "a.col.core-terms"`, `"name": "core-terms"`, `"target": "b.col.core#5001"`} {
		if !strings.Contains(line, want) {
			t.Errorf("the entry holds %s: %q", want, line)
		}
	}
	if strings.Contains(line, "members") || strings.Contains(line, "summary") {
		t.Errorf("the entry holds no content of its own: %q", line)
	}
	before := readFile(t, a, "a.jsonl")
	for _, args := range [][]string{{"b.col.core"}, {"b#5001", "--name", "core-terms"}, {"b.col.core", "--name", "Core"}} {
		if out := run(t, a, append([]string{"reference"}, args...)...); !ok(out) || readFile(t, a, "a.jsonl") != before {
			t.Errorf("%v: the default or the stored name repeats as one entry, exit 0: %s", args, out)
		}
	}
	if out := run(t, a, "reference", "b.col.core", "--name", "other"); ok(out) || !strings.Contains(out, "the name is fixed") || readFile(t, a, "a.jsonl") != before {
		t.Errorf("another name for the same target is refused: %s", out)
	}
}

func TestReferenceToACollectionTakesTheForeignNameByDefault(t *testing.T) {
	a, _ := colHost(t, aOwn, "", nil)
	if out := run(t, a, "reference", "b.col.core"); !ok(out) || !strings.Contains(out, "a.col.core#") {
		t.Errorf("the handle comes from the foreign name: %s", out)
	}
}

func TestReferenceToACollectionRefusesATakenHandle(t *testing.T) {
	a, _ := colHost(t, aOwn+`{"id": "0c01", "kind": "collection", "name": "Core terms", "summary": "Mine.", "members": [], "form": "list"}`+"\n", "", nil)
	before := readFile(t, a, "a.jsonl")
	if out := run(t, a, "reference", "b.col.core", "--name", "core-terms"); ok(out) || !strings.Contains(out, "is taken") || readFile(t, a, "a.jsonl") != before {
		t.Errorf("a name whose handle another entry holds is refused: %s", out)
	}
	if out := run(t, a, "reference", "b.trm.alpha", "--name", "x"); ok(out) || !strings.Contains(out, "is a term") {
		t.Errorf("--name belongs to a collection reference: %s", out)
	}
}

const colDoc = "# Doc\n\n<!-- okf:glossary a.col.core-terms -->\n<!-- /okf:glossary -->\n"

// A collection reference shows the origin members without the origin's drafts and the own
// children of the terms it reaches, in blocks too; the origin root does not show the own child.
func TestRenderOfACollectionReferenceAddsOwnChildren(t *testing.T) {
	a, b := colHost(t, aOwn+`{"id": "0a01", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}
{"id": "0a02", "kind": "term", "name": "Under", "summary": "Own child of Alpha.", "status": "draft", "parents": ["0a01"]}
{"id": "0a03", "kind": "colref", "name": "core-terms", "handle": "a.col.core-terms", "target": "b.col.core#5001"}
`, "", map[string]string{"doc.md": colDoc})
	out := stdoutOf(run(t, a, "render", "core-terms"))
	for _, want := range []string{"Alpha", "Delta", "Under"} {
		if !strings.Contains(out, want) {
			t.Errorf("render lists %s: %s", want, out)
		}
	}
	if strings.Contains(out, "Hidden") || strings.Contains(out, "Own\n") {
		t.Errorf("render omits the origin's draft and unrelated own terms: %s", out)
	}
	if out := stdoutOf(run(t, b, "render", "Core")); strings.Contains(out, "Under") || !strings.Contains(out, "Delta") {
		t.Errorf("the origin root does not list the own term of a: %s", out)
	}
	if out := run(t, a, "update"); !ok(out) || !strings.Contains(out, "doc.md:3  a.col.core-terms  updated\n") {
		t.Fatalf("update resolves the colref marker: %s", out)
	}
	if got, want := blockContent(t, readFile(t, a, "doc.md")), stdoutOf(run(t, a, "render", "a.col.core-terms")); got != want {
		t.Errorf("the block holds the render: %q vs %q", got, want)
	}
	// a foreign rename changes the target's handle only: the own handle and the marker stay
	if out := run(t, b, "rename", "Core", "Kernel"); !ok(out) {
		t.Fatalf("rename in b: %s", out)
	}
	if line := lineOf(t, a, "a.jsonl", `"colref"`); !strings.Contains(line, `"target": "b.col.core#5001"`) {
		t.Fatalf("the stored target is stale before update: %q", line)
	}
	if out := run(t, a, "validate"); !strings.Contains(out, "by the handle b.col.core#5001, but that entry is now called b.col.kernel#5001") {
		t.Errorf("validate warns about the stale colref target: %s", out)
	}
	if out := run(t, a, "update"); !ok(out) || !strings.Contains(out, "doc.md:3  a.col.core-terms  unchanged\n") {
		t.Errorf("the marker still resolves after the foreign rename: %s", out)
	}
	line := lineOf(t, a, "a.jsonl", `"colref"`)
	if !strings.Contains(line, `"target": "b.col.kernel#5001"`) || !strings.Contains(line, `"handle": "a.col.core-terms"`) {
		t.Errorf("update heals the target and keeps the own handle: %q", line)
	}
	if out := run(t, a, "validate", "docs"); !ok(out) {
		t.Errorf("validate docs resolves the marker too: %s", out)
	}
}

func TestAssignOfACollectionReferenceCountsItsTerms(t *testing.T) {
	a, _ := colHost(t, aOwn+`{"id": "0a03", "kind": "colref", "name": "core-terms", "handle": "a.col.core-terms", "target": "b.col.core#5001"}
{"id": "0c01", "kind": "collection", "name": "Mine", "summary": "Mine.", "members": [], "form": "list"}
`, "", nil)
	out := run(t, a, "assign", "Mine", "core-terms", "--dry-run")
	if !ok(out) || !strings.Contains(out, "joins: b.trm.alpha#1111\n") || !strings.Contains(out, "joins: b.trm.delta#1112\n") || strings.Contains(out, "hidden") {
		t.Errorf("assign counts the origin members, no draft: %s", out)
	}
}

// A collection reference closes no cycle by itself; the write that makes the own collection hold
// it is refused, and so is the one that closes the cycle from the origin side (R18, D66). The
// reference named `outer` and its target `Outer` are one entry for assign, not an ambiguous name.
func TestCollectionReferencesAcrossRegistersRefuseTheClosingAssign(t *testing.T) {
	const back = `{"id": "5002", "kind": "colref", "name": "mine", "handle": "b.col.mine", "target": "a.col.mine#0c01"}
{"id": "5003", "kind": "collection", "name": "Outer", "summary": "O.", "members": ["5002"], "form": "list"}
`
	aReg := aOwn + `{"id": "0c01", "kind": "collection", "name": "Mine", "summary": "Mine.", "members": [], "form": "list"}` + "\n"
	a, _ := colHost(t, aReg, back, nil)
	if out := run(t, a, "reference", "b.col.outer"); !ok(out) {
		t.Fatalf("the reference alone closes no cycle: %s", out)
	}
	before := readFile(t, a, "a.jsonl")
	if out := run(t, a, "assign", "Mine", "outer"); ok(out) || !strings.Contains(out, "cycle") || readFile(t, a, "a.jsonl") != before {
		t.Errorf("assign refuses the collection reference that holds the collection back: %s", out)
	}
	// the other order: a nests the reference first, then b wants to hold the way back
	a, b := colHost(t, aReg+`{"id": "0a03", "kind": "colref", "name": "core", "handle": "a.col.core", "target": "b.col.core#5001"}
`, `{"id": "5002", "kind": "colref", "name": "mine", "handle": "b.col.mine", "target": "a.col.mine#0c01"}
`, nil)
	if out := run(t, a, "assign", "Mine", "core"); !ok(out) {
		t.Fatalf("a may nest the reference of b.col.core: %s", out)
	}
	before = readFile(t, b, "b.jsonl")
	if out := run(t, b, "assign", "Core", "b.col.mine"); ok(out) || !strings.Contains(out, "cycle") || readFile(t, b, "b.jsonl") != before {
		t.Errorf("assign refuses the member that closes the cycle across registers: %s", out)
	}
}

// A bare ID that several available registers hold is ambiguous for assign and unassign.
func TestAssignRefusesABareIDOfSeveralRegisters(t *testing.T) {
	a, _ := colHost(t, `{"id": "1111", "kind": "term", "name": "Own", "summary": "Mine.", "status": "approved"}
{"id": "0c01", "kind": "collection", "name": "Mine", "summary": "Mine.", "members": ["1111"], "form": "list"}
`, "", nil)
	for _, verb := range []string{"assign", "unassign"} {
		out := run(t, a, verb, "Mine", "1111")
		if ok(out) || !strings.Contains(out, "a.trm.own#1111") || !strings.Contains(out, "b.trm.alpha#1111") {
			t.Errorf("%s lists every hit of the ID: %s", verb, out)
		}
	}
	if out := run(t, a, "unassign", "Mine", "a.trm.own"); !ok(out) {
		t.Errorf("the handle names the own entry: %s", out)
	}
}

// b holds a term reference back to a term of a, the register that reads. The term is not in a
// register the host lacks: it shows, with its own children, and nothing is reported missing.
func TestCollectionReferenceShowsATermThatTheOriginReferencesBack(t *testing.T) {
	a, _ := colHost(t, `{"id": "0001", "kind": "term", "name": "Own", "summary": "Mine, a draft.", "status": "draft"}
{"id": "0002", "kind": "term", "name": "Kid", "summary": "Below Own.", "status": "draft", "parents": ["0001"]}
{"id": "0a03", "kind": "colref", "name": "plus", "handle": "a.col.plus", "target": "b.col.plus#5010"}
`, `{"id": "5011", "kind": "termref", "target": "a.trm.own#0001", "reach": "term"}
{"id": "5010", "kind": "collection", "name": "Plus", "summary": "P.", "members": ["5011", "1112"], "form": "list"}
`, nil)
	out := run(t, a, "render", "a.col.plus")
	for _, want := range []string{"**Own**", "**Kid**", "**Delta**"} {
		if !ok(out) || !strings.Contains(out, want) {
			t.Errorf("render lists %s: %s", want, out)
		}
	}
	if strings.Contains(out, "missing") || strings.Contains(out, "incomplete") {
		t.Errorf("the own register is no missing register: %s", out)
	}
}

// host3 is colHost with a third register c, which a includes with b. b holds Wrap (form table)
// with a collection reference to c.col.deep and one to d.col.gone, a register the host lacks.
func host3(t *testing.T, aRegister string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"config/okf/config.toml": "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\nc = \"../../c/c.jsonl\"\n",
		"a/.okf.toml":            "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\ninclude = [\"b\", \"c\"]\n",
		"a/a.jsonl":              aRegister,
		"a/doc.md":               "<!-- okf:glossary a.col.wrap -->\n<!-- /okf:glossary -->\n",
		"b/b.jsonl": `{"id": "6001", "kind": "term", "name": "Beta", "summary": "In b.", "status": "approved"}
{"id": "6002", "kind": "colref", "name": "deep", "handle": "b.col.deep", "target": "c.col.deep#7001"}
{"id": "6003", "kind": "colref", "name": "gone", "handle": "b.col.gone", "target": "d.col.gone#8001"}
{"id": "6004", "kind": "collection", "name": "Wrap", "summary": "W.", "members": ["6001", "6002", "6003"], "form": "table"}
`,
		"c/c.jsonl": `{"id": "7002", "kind": "term", "name": "Zeta", "summary": "In c.", "status": "approved"}
{"id": "7001", "kind": "collection", "name": "Deep", "summary": "D.", "members": ["7002"], "form": "list"}
`,
	}
	writeHost(t, dir, files)
	return filepath.Join(dir, "a")
}

// A collection reference follows the references of the origin collection to a third register, takes
// the form of the collection it names, and reports a missing register instead of showing less.
func TestCollectionReferenceFollowsReferencesOfTheOriginAndReportsMissingRegisters(t *testing.T) {
	a := host3(t, aOwn+`{"id": "0a03", "kind": "colref", "name": "wrap", "handle": "a.col.wrap", "target": "b.col.wrap#6004"}
`)
	out := run(t, a, "render", "a.col.wrap")
	if !ok(out) || !strings.Contains(out, "Beta") || !strings.Contains(out, "Zeta") {
		t.Errorf("the terms of b and of the third register c are listed: %s", out)
	}
	if !strings.Contains(out, "|") {
		t.Errorf("the form of the origin collection is table: %s", out)
	}
	if !strings.Contains(out, "incomplete: the terms of d are missing") {
		t.Errorf("the register d is reported missing: %s", out)
	}
	if out := run(t, a, "update"); !strings.Contains(out, "register 'd'") || strings.Contains(readFile(t, a, "doc.md"), "Zeta") {
		t.Errorf("update skips the block that would be incomplete: %s", out)
	}
}

// show names the collection reference that shows the term: the own child of a foreign member.
func TestShowNamesTheCollectionReferenceThatShowsTheTerm(t *testing.T) {
	a, _ := colHost(t, aOwn+`{"id": "0a01", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}
{"id": "0a02", "kind": "term", "name": "Under", "summary": "Own child of Alpha.", "status": "approved", "parents": ["0a01"]}
{"id": "0a03", "kind": "colref", "name": "core-terms", "handle": "a.col.core-terms", "target": "b.col.core#5001"}
`, "", nil)
	if out := run(t, a, "show", "Under"); !ok(out) || !strings.Contains(out, "a.col.core-terms") {
		t.Errorf("show Under names the collection reference: %s", out)
	}
	if out := run(t, a, "show", "b.trm.delta"); !strings.Contains(out, "a.col.core-terms") {
		t.Errorf("show of a foreign term brought by the reference names it: %s", out)
	}
}

// Every query form meets the one ambiguity rule: a name that an own term and a referenced foreign
// term share lists both, and the plan writes nothing.
func TestAssignRefusesANameOfSeveralEntries(t *testing.T) {
	a, _ := colHost(t, `{"id": "0001", "kind": "term", "name": "Alpha", "summary": "Own alpha.", "status": "approved"}
{"id": "0a01", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}
{"id": "0c01", "kind": "collection", "name": "Mine", "summary": "Mine.", "members": [], "form": "list"}
`, "", nil)
	before := readFile(t, a, "a.jsonl")
	out := run(t, a, "assign", "Mine", "alpha")
	if ok(out) || !strings.Contains(out, "a.trm.alpha#0001") || !strings.Contains(out, "b.trm.alpha#1111") || readFile(t, a, "a.jsonl") != before {
		t.Errorf("assign lists every hit of the name: %s", out)
	}
}

// A rerun of the verb by the name that the reference and its target share is the same target:
// exit 0, no second entry.
func TestReferenceRerunByTheSharedNameIsIdempotent(t *testing.T) {
	a, _ := colHost(t, aOwn, "", nil)
	if out := run(t, a, "reference", "b.col.core"); !ok(out) {
		t.Fatalf("first run: %s", out)
	}
	before := readFile(t, a, "a.jsonl")
	if out := run(t, a, "reference", "Core"); !ok(out) || readFile(t, a, "a.jsonl") != before {
		t.Errorf("a rerun by name exits 0 and writes nothing: %s", out)
	}
}

// b references c's Parent and Child; its collection Plus holds only Parent. Plus in b shows Child
// through b's own reference chain, and a collection reference to Plus in a shows it too (R21).
func TestCollectionReferenceKeepsTheReferenceChainsOfTheOrigin(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"config/okf/config.toml": "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\nc = \"../../c/c.jsonl\"\n",
		"a/.okf.toml":            "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\ninclude = [\"b\", \"c\"]\n",
		"b/.okf.toml":            "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\ninclude = [\"c\"]\n",
		"a/a.jsonl":              `{"id": "0a03", "kind": "colref", "name": "plus", "handle": "a.col.plus", "target": "b.col.plus#6004"}` + "\n",
		"b/b.jsonl": `{"id": "6001", "kind": "termref", "target": "c.trm.parent#7001", "reach": "term"}
{"id": "6002", "kind": "termref", "target": "c.trm.child#7002", "reach": "term"}
{"id": "6004", "kind": "collection", "name": "Plus", "summary": "P.", "members": ["6001"], "form": "list"}
`,
		"c/c.jsonl": `{"id": "7001", "kind": "term", "name": "Parent", "summary": "Top.", "status": "approved"}
{"id": "7002", "kind": "term", "name": "Child", "summary": "Below.", "status": "approved", "parents": ["7001"]}
`,
	}
	writeHost(t, dir, files)
	b := stdoutOf(run(t, filepath.Join(dir, "b"), "render", "Plus"))
	a := stdoutOf(run(t, filepath.Join(dir, "a"), "render", "a.col.plus"))
	if !strings.Contains(b, "**Child**") || !strings.Contains(b, "**Parent**") {
		t.Fatalf("the origin shows the chain: %s", b)
	}
	if a != b {
		t.Errorf("the collection reference shows what the origin shows:\n%s\nvs\n%s", a, b)
	}
}

// The origin collection holds a reference of reach subtree: a collection reference shows the branch too.
func TestCollectionReferenceShowsTheSubtreeOfAnOriginReference(t *testing.T) {
	dir := t.TempDir()
	writeHost(t, dir, map[string]string{
		"config/okf/config.toml": "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\nc = \"../../c/c.jsonl\"\n",
		"a/.okf.toml":            "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\ninclude = [\"b\", \"c\"]\n",
		"b/.okf.toml":            "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\ninclude = [\"c\"]\n",
		"a/a.jsonl":              `{"id": "0a03", "kind": "colref", "name": "plus", "handle": "a.col.plus", "target": "b.col.plus#6004"}` + "\n",
		"b/b.jsonl": `{"id": "6001", "kind": "termref", "target": "c.trm.parent#7001", "reach": "subtree"}
{"id": "6004", "kind": "collection", "name": "Plus", "summary": "P.", "members": ["6001"], "form": "list"}
`,
		"c/c.jsonl": `{"id": "7001", "kind": "term", "name": "Parent", "summary": "Top.", "status": "approved"}
{"id": "7002", "kind": "term", "name": "Child", "summary": "Below.", "status": "approved", "parents": ["7001"]}
{"id": "7003", "kind": "term", "name": "Grandchild", "summary": "Below.", "status": "approved", "parents": ["7002"]}
`,
	})
	b := stdoutOf(run(t, filepath.Join(dir, "b"), "render", "Plus"))
	a := stdoutOf(run(t, filepath.Join(dir, "a"), "render", "a.col.plus"))
	if !strings.Contains(b, "**Grandchild**") || a != b {
		t.Errorf("the collection reference shows the branch the origin shows:\n%s\nvs\n%s", a, b)
	}
	if out := run(t, filepath.Join(dir, "a"), "reference", "b.col.plus", "--reach", "subtree"); ok(out) || !strings.Contains(out, "only a term reference has a reach") {
		t.Errorf("--reach belongs to a term reference: %s", out)
	}
}
