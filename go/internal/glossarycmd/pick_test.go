package glossarycmd_test

import (
	"strings"
	"testing"
)

// One resolver names the own entry of add --parent, add --collection --member, assign and
// unassign: a query that an own entry and a referenced foreign entry both answer to is ambiguous
// and lists both hits, whichever verb asks.
func TestEveryPickOfAnOwnEntryRefusesAnAmbiguousNameAndListsBothHits(t *testing.T) {
	a, _ := colHost(t, `{"id": "0001", "kind": "term", "name": "Alpha", "summary": "Own alpha.", "status": "approved"}
{"id": "0a01", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}
{"id": "0c01", "kind": "collection", "name": "Mine", "summary": "Mine.", "members": [], "form": "list"}
`, "", nil)
	before := readFile(t, a, "a.jsonl")
	for _, args := range [][]string{
		{"add", "--name", "Child", "--summary", "A child.", "--parent", "Alpha"},
		{"add", "--collection", "--name", "Fresh", "--summary", "F.", "--member", "Alpha"},
		{"assign", "Mine", "Alpha"},
		{"unassign", "Mine", "Alpha"},
	} {
		out := run(t, a, args...)
		if ok(out) || !strings.Contains(out, "is ambiguous: ") || !strings.Contains(out, "a.trm.alpha#0001") || !strings.Contains(out, "b.trm.alpha#1111") {
			t.Errorf("%v lists both hits: %s", args, out)
		}
	}
	if readFile(t, a, "a.jsonl") != before {
		t.Error("a refused pick writes nothing")
	}
}

// A foreign term that the register references directly stands for its reference; one it does not
// reference is refused with the way to reference it, also when only the handle names it.
func TestPickOfAForeignTermUsesItsDirectReferenceOrSaysHowToGetOne(t *testing.T) {
	a, _ := colHost(t, `{"id": "0a01", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}
{"id": "0c01", "kind": "collection", "name": "Mine", "summary": "Mine.", "members": [], "form": "list"}
`, "", nil)
	if out := run(t, a, "assign", "Mine", "b.trm.alpha"); !ok(out) || !strings.Contains(readFile(t, a, "a.jsonl"), `"members": ["0a01"]`) {
		t.Errorf("the foreign handle stands for the direct reference: %s", out)
	}
	if out := run(t, a, "assign", "Mine", "b.trm.delta"); ok(out) || !strings.Contains(out, "reference it first (okf glossary reference b.trm.delta)") {
		t.Errorf("an unreferenced term says how to reference it: %s", out)
	}
	if out := run(t, a, "assign", "Mine", "Delta"); ok(out) || !strings.Contains(out, "reference it first") {
		t.Errorf("the hint also finds an unreferenced term by name: %s", out)
	}
}

// threeHosts is a host of a (reads), b and c, each with the given register; a includes b and c.
func threeHosts(t *testing.T, aReg, bReg, cReg string) string {
	t.Helper()
	dir := t.TempDir()
	writeHost(t, dir, map[string]string{
		"config/okf/config.toml": "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\nc = \"../../c/c.jsonl\"\n",
		"a/.okf.toml":            "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\ninclude = [\"b\", \"c\"]\n",
		"a/a.jsonl":              aReg,
		"b/b.jsonl":              bReg,
		"c/c.jsonl":              cReg,
	})
	return dir + "/a"
}

const mineCollection = `{"id": "0c01", "kind": "collection", "name": "Mine", "summary": "Mine.", "members": [], "form": "list"}` + "\n"

// A name that no entry of the own register answers to and that several available registers hold
// lists them all and says to reference one first.
func TestPickOfAnUnreferencedNameThatSeveralRegistersHoldListsThem(t *testing.T) {
	a := threeHosts(t, mineCollection,
		`{"id": "1111", "kind": "term", "name": "Twin", "summary": "In b.", "status": "approved"}`+"\n",
		`{"id": "2222", "kind": "term", "name": "Twin", "summary": "In c.", "status": "approved"}`+"\n")
	out := run(t, a, "assign", "Mine", "Twin")
	if ok(out) || !strings.Contains(out, "reference one first") || !strings.Contains(out, "b.trm.twin#1111") || !strings.Contains(out, "c.trm.twin#2222") {
		t.Errorf("both unreferenced hits are listed: %s", out)
	}
}

// A foreign term that the register reaches only through a chain of references is no direct
// reference: the refusal names the chain, not a subtree.
func TestPickOfATermReachedOnlyThroughAChainNamesTheChain(t *testing.T) {
	a := threeHosts(t, `{"id": "0a01", "kind": "termref", "target": "b#6001", "reach": "term"}`+"\n"+mineCollection,
		`{"id": "6001", "kind": "termref", "target": "c.trm.gamma#7001", "reach": "term"}`+"\n",
		`{"id": "7001", "kind": "term", "name": "Gamma", "summary": "In c.", "status": "approved"}`+"\n")
	out := run(t, a, "assign", "Mine", "c.trm.gamma")
	if ok(out) || !strings.Contains(out, "only through the reference chain of 0a01") || strings.Contains(out, "subtree") {
		t.Errorf("the chain is named: %s", out)
	}
}

// A foreign collection that the register references directly stands for its collection reference.
func TestPickOfAForeignCollectionUsesItsCollectionReference(t *testing.T) {
	a, _ := colHost(t, `{"id": "0a03", "kind": "colref", "name": "core-terms", "handle": "a.col.core-terms", "target": "b.col.core#5001"}
`+mineCollection, "", nil)
	if out := run(t, a, "assign", "Mine", "b.col.core"); !ok(out) || !strings.Contains(readFile(t, a, "a.jsonl"), `"members": ["0a03"]`) {
		t.Errorf("assign takes the foreign collection handle for the collection reference: %s", out)
	}
	if out := run(t, a, "add", "--collection", "--name", "Fresh", "--summary", "F.", "--member", "b.col.core"); !ok(out) || !strings.Contains(readFile(t, a, "a.jsonl"), `"members": ["0a03"]`) {
		t.Errorf("--member takes it too: %s", out)
	}
	if out := run(t, a, "assign", "Mine", "b.col.other"); ok(out) {
		t.Errorf("a collection the register does not reference is refused: %s", out)
	}
}
