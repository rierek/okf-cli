package glossarycmd_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// impactRegister is the register of a: a term reference to Gamma (c) held by a collection, and a
// document block that shows the collection.
const impactRegister = `{"id": "0001", "kind": "term", "name": "Own", "summary": "Mine.", "status": "approved"}
{"id": "0002", "kind": "termref", "target": "c.trm.gamma#c001", "reach": "term"}
{"id": "0003", "kind": "collection", "name": "Mine", "summary": "Mine.", "description": "Mine.", "members": ["0002"]}
{"id": "9001", "kind": "term", "name": "Mine too", "summary": "Same ID everywhere.", "status": "approved"}
`

const impactDocs = "<!-- okf:glossary a.col.mine -->\n- stale\n<!-- /okf:glossary -->\n"

func TestImpactGoldens(t *testing.T) {
	a, _, _ := refHost(t, impactRegister, map[string]string{"docs/x.md": impactDocs})
	golden(t, "impact-text", run(t, a, "impact", "c.trm.gamma"))
	golden(t, "impact-json", run(t, a, "impact", "c.trm.gamma", "--json"))
}

// Criterion 11: an ID that several registers hold exits non-zero and lists every hit; no hit exits 3.
func TestImpactRefusesAnAmbiguousIDAndFindsNothingForAnUnknownOne(t *testing.T) {
	a, _, _ := refHost(t, impactRegister, nil)
	out := run(t, a, "impact", "9001")
	if !strings.Contains(out, "exit: 2\n") {
		t.Errorf("an ambiguous ID must exit non-zero:\n%s", out)
	}
	for _, hit := range []string{"a.trm.mine-too#9001", "b.trm.dup#9001", "c.trm.dup-two#9001"} {
		if !strings.Contains(out, hit) {
			t.Errorf("every hit is listed, lacks %s:\n%s", hit, out)
		}
	}
	if out := run(t, a, "impact", "c.trm.nothing"); !strings.Contains(out, "exit: 3\n") {
		t.Errorf("no hit exits 3:\n%s", out)
	}
}

// Criterion 10: `reference` in a dependent register writes the dependent's file only; the register
// file of the origin stays as it was, and the new reference is a use of the term.
func TestReferenceLeavesTheOriginUnchangedAndImpactSeesIt(t *testing.T) {
	a, _, c := refHost(t, ownRegister, nil)
	before, err := os.ReadFile(filepath.Join(c, "c.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if out := run(t, a, "reference", "c.trm.grand"); !ok(out) {
		t.Fatalf("reference failed:\n%s", out)
	}
	after, err := os.ReadFile(filepath.Join(c, "c.jsonl"))
	if err != nil || string(after) != string(before) {
		t.Errorf("the origin register changed (%v):\n%s", err, after)
	}
	if out := run(t, a, "impact", "c.trm.grand"); !regexp.MustCompile(`reference +a +a#`).MatchString(out) {
		t.Errorf("impact does not list the new reference of a:\n%s", out)
	}
}

// An ambiguous ID in --json carries every hit in the error data.
func TestImpactAmbiguityJSONListsTheHits(t *testing.T) {
	a, _, _ := refHost(t, impactRegister, nil)
	out := run(t, a, "impact", "9001", "--json")
	for _, hit := range []string{`"hits": [`, `"handle": "b.trm.dup"`, `"handle": "c.trm.dup-two"`, `"ok": false`} {
		if !strings.Contains(out, hit) {
			t.Errorf("lacks %s:\n%s", hit, out)
		}
	}
}

func TestImpactIgnoresDocumentsOfANestedCatalogue(t *testing.T) {
	block := openEntrances + "- old\n" + closeBlock
	root := blockRoot(t, map[string]string{"docs/a.md": block, "nested/.okf.toml": "", "nested/b.md": block})
	out := run(t, root, "impact", "demo.col.entrances")
	if !strings.Contains(out, "docs/a.md") {
		t.Errorf("the own document is counted: %s", out)
	}
	if strings.Contains(out, "nested/b.md") {
		t.Errorf("the nested catalogue's document is not listed: %s", out)
	}
}
