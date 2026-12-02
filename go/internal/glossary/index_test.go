package glossary

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestIndexListsOwnTermsAndReferencedForeignTerms(t *testing.T) {
	own := `{"id": "9999", "kind": "term", "name": "Zeta", "status": "draft"}
{"id": "1111", "kind": "term", "name": "Beta", "status": "approved"}
{"id": "2222", "kind": "termref", "target": "softarch.trm.capability#9dc1", "reach": "term"}
{"id": "3333", "kind": "collection", "name": "Group", "form": "list"}
{"id": "4444", "kind": "removed"}
{"id": "5555", "kind": "term", "name": "Alpha"}
{"id": "6666", "kind": "termref", "target": "softarch.trm.hidden#bbbb", "reach": "term"}
`
	softarch := `{"id": "9dc1", "kind": "term", "name": "Capability", "status": "approved"}
{"id": "aaaa", "kind": "term", "name": "Interface", "status": "approved"}
{"id": "bbbb", "kind": "term", "name": "Hidden", "status": "draft"}
{"id": "cccc", "kind": "collection", "name": "Foreign group", "form": "list"}
`
	root := acrossHost(t, "[registers]\nsoftarch = \"../../softarch.jsonl\"\n", map[string]string{
		"root/.okf.toml": "[register]\nscope = \"ham\"\nfile = \"ham.jsonl\"\ninclude = [\"softarch\"]\n",
		"root/ham.jsonl": own,
		"softarch.jsonl": softarch,
	})
	set, err := OpenAll(filepath.Join(root, "root"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range set.Index() {
		got = append(got, e.Handle+" "+e.Origin)
	}
	// own terms in ID order, drafts kept; no collection, reference or tombstone; the referenced
	// foreign term only, no unreferenced one (Interface), no foreign draft (Hidden)
	want := []string{"ham.trm.beta own", "ham.trm.alpha own", "ham.trm.zeta own", "softarch.trm.capability referenced"}
	if !slices.Equal(got, want) {
		t.Errorf("index %q, want %q", got, want)
	}
}

func TestIndexOfEmptyRegisterIsEmpty(t *testing.T) {
	set := &Set{Own: &Register{Scope: "demo"}}
	if got := set.Index(); len(got) != 0 {
		t.Errorf("index of an empty register: %v", got)
	}
}
