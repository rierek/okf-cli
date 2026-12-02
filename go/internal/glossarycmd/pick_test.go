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
