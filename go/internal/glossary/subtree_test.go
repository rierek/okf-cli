package glossary

import (
	"slices"
	"testing"
)

func readRegister(t *testing.T, scope, data string) *Register {
	t.Helper()
	reg, err := Read(scope, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func names(recs []*Record) []string {
	var out []string
	for _, rec := range recs {
		out = append(out, rec.Name)
	}
	slices.Sort(out)
	return out
}

// The subtree follows parent links, also those that go through a term reference of the origin, and
// a cycle written by hand ends the walk.
func TestSubtreeOfFollowsParentsThroughReferencesAndEndsOnACycle(t *testing.T) {
	origin := readRegister(t, "o", `{"id": "0001", "kind": "term", "name": "Root", "parents": ["0004"]}
{"id": "0002", "kind": "term", "name": "Kid", "parents": ["0001"]}
{"id": "0003", "kind": "termref", "target": "o#0001", "reach": "term"}
{"id": "0004", "kind": "term", "name": "Loop", "parents": ["0002"]}
{"id": "0005", "kind": "term", "name": "ViaRef", "parents": ["0003"]}
{"id": "0006", "kind": "term", "name": "Other"}
`)
	set := &Set{Own: readRegister(t, "a", ""), Others: []*Register{origin}}
	root := &origin.Records[0]
	if got := names(set.subtreeOf(root, origin)); !slices.Equal(got, []string{"Kid", "Loop", "ViaRef"}) {
		t.Errorf("descendants, the cycle member and the child of the reference included, the term itself not: %v", got)
	}
}

// A foreign draft is no part of the visible subtree, an own draft is not asked about.
func TestVisibleSubtreeLeavesOutForeignDrafts(t *testing.T) {
	origin := readRegister(t, "o", `{"id": "0001", "kind": "term", "name": "Root", "status": "approved"}
{"id": "0002", "kind": "term", "name": "Kid", "status": "approved", "parents": ["0001"]}
{"id": "0003", "kind": "term", "name": "Wip", "status": "draft", "parents": ["0001"]}
`)
	set := &Set{Own: readRegister(t, "a", `{"id": "0a01", "kind": "termref", "target": "o#0001", "reach": "subtree"}`+"\n"), Others: []*Register{origin}}
	if got := names(set.visibleSubtree(&origin.Records[0], origin)); !slices.Equal(got, []string{"Kid"}) {
		t.Errorf("only the published descendant: %v", got)
	}
}

// A cycle that runs through two registers is reported once, however the walk enters it; one inside
// a single register is not this check's.
func TestHierarchyCyclesReportsCrossRegisterCyclesOnce(t *testing.T) {
	a := readRegister(t, "a", `{"id": "0001", "kind": "term", "name": "X", "parents": ["0a01"]}
{"id": "0a01", "kind": "termref", "target": "b#0002", "reach": "term"}
{"id": "0002", "kind": "term", "name": "Own1", "parents": ["0003"]}
{"id": "0003", "kind": "term", "name": "Own2", "parents": ["0002"]}
`)
	b := readRegister(t, "b", `{"id": "0002", "kind": "term", "name": "Y", "parents": ["0b01"]}
{"id": "0b01", "kind": "termref", "target": "a#0001", "reach": "term"}
`)
	set := &Set{Own: a, Others: []*Register{b}}
	cycles, unchecked := set.hierarchyCycles()
	if len(cycles) != 1 || len(cycles[0]) != 2 || len(unchecked) != 0 {
		t.Fatalf("one cycle of two terms, nothing unchecked: %v %v", cycles, unchecked)
	}
	// an unreachable register is named
	b.Records[1].Target = "z#0001"
	if _, unchecked := set.hierarchyCycles(); !slices.Equal(unchecked, []string{"z"}) {
		t.Errorf("the register no one gives is named: %v", unchecked)
	}
}

// A parent that is a foreign draft is dropped from the pointers a view shows.
func TestPointersLeaveOutAForeignDraft(t *testing.T) {
	b := readRegister(t, "b", `{"id": "0002", "kind": "term", "name": "Wip", "status": "draft"}
{"id": "0003", "kind": "term", "name": "Done", "status": "approved"}
`)
	a := readRegister(t, "a", `{"id": "0a01", "kind": "termref", "target": "b#0002", "reach": "term"}
{"id": "0a02", "kind": "termref", "target": "b#0003", "reach": "term"}
{"id": "0a03", "kind": "term", "name": "Mine", "status": "draft"}
`)
	set := &Set{Own: a, Others: []*Register{b}}
	got := set.Pointers(a, []string{"0a01", "0a02", "0a03"})
	if !slices.Equal(got, []string{"b#0003", "a.trm.mine"}) {
		t.Errorf("the draft of b is out, the own draft stays: %v", got)
	}
}
