package glossary

import (
	"fmt"
	"strings"
	"testing"
)

// perfHost lays out the profiled shape: register a holds a subtree of `terms` approved terms (a
// tree of fan-out 5 below Term0001), register b holds `refs` term references to the first `refs`
// terms (the top of the tree, so they chain as referenced children) and the collection All, whose
// member is the reference to the root with reach subtree. Both are mapped, so a write in a
// checks b as a dependent and a render in b walks its references.
func perfHost(tb testing.TB, terms, refs int) (rootA, rootB string) {
	var a, b strings.Builder
	for i := 1; i <= terms; i++ {
		parent := ""
		if i > 1 {
			parent = fmt.Sprintf(`, "parents": ["%04x"]`, (i-2)/5+1)
		}
		fmt.Fprintf(&a, `{"id": "%04x", "kind": "term", "name": "Term%04d", "status": "approved"%s}`+"\n", i, i, parent)
	}
	for i := 0; i < refs; i++ {
		reach := "term"
		if i == 0 {
			reach = "subtree"
		}
		fmt.Fprintf(&b, `{"id": "r%03x", "kind": "termref", "target": "a.trm.term#%04x", "reach": "%s"}`+"\n", i, i+1, reach)
	}
	b.WriteString(`{"id": "c000", "kind": "collection", "name": "All", "members": ["r000"]}` + "\n")
	dir := acrossHost(tb, "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\n", map[string]string{
		"a/.okf.toml": "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\n",
		"a/a.jsonl":   a.String(),
		"b/.okf.toml": "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\ninclude = [\"a\"]\n",
		"b/b.jsonl":   b.String(),
	})
	return dir + "/a", dir + "/b"
}

func BenchmarkRender(b *testing.B) {
	for _, refs := range []int{200, 1000} {
		b.Run(fmt.Sprint(refs, "refs"), func(b *testing.B) {
			_, root := perfHost(b, 2000, refs)
			for b.Loop() {
				set, err := OpenAll(root)
				if err != nil {
					b.Fatal(err)
				}
				col, err := set.Own.Collection("All")
				if err != nil {
					b.Fatal(err)
				}
				set.Render(col)
			}
		})
	}
}

func BenchmarkShow(b *testing.B) {
	_, root := perfHost(b, 2000, 200)
	for b.Loop() {
		set, err := OpenAll(root)
		if err != nil {
			b.Fatal(err)
		}
		for _, q := range []string{"Term0001", "Term0002", "Term0003", "Term0800"} {
			set.Lookup(q, false)
		}
	}
}

// BenchmarkWriteReach is a reach-changing write in a with the dependent b mapped and holding 200
// term references into the subtree.
func BenchmarkWriteReach(b *testing.B) {
	root, _ := perfHost(b, 2000, 200)
	for b.Loop() {
		set, err := OpenAll(root)
		if err != nil {
			b.Fatal(err)
		}
		if p := set.PlanSet("Term1500", []string{"parents=0002"}, NewDependentCheck(root)); p.Refused() {
			b.Fatal(p.Refusals)
		}
	}
}

// A write that takes a term out of a referenced subtree is seen by the dependent check: the plan's
// state of the own register is read afresh, not through what the host's Set kept of the old one.
func TestDependentCheckSeesTheReachAWriteChanges(t *testing.T) {
	root, _ := perfHost(t, 20, 5)
	set, err := OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	// Term0010 (id 000a) lies in the subtree of Term0001, which the reference r000 of b brings with reach subtree.
	p := set.PlanSet("Term0010", []string{"parents="}, NewDependentCheck(root))
	if len(p.Findings) == 0 || !strings.Contains(p.Findings[0].Message, "no longer reaches a.trm.term0010") {
		t.Fatalf("a term that leaves the subtree of a dependent's reference must be reported: %+v", p.Findings)
	}
}
