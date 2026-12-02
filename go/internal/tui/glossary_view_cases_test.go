package tui

import (
	keybind "github.com/charmbracelet/bubbles/key"

	"slices"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
)

// Registers for the chain: the own colref Chain points at the colref Relay of ext, which points at
// the collection Far of third. The origin is third, not ext.
const (
	chainOwn = ownRegister + `{"id":"a00c","kind":"colref","name":"Chain","target":"ext.col.relay#e0c2"}
`
	chainExt   = extRegister + `{"id":"e0c2","kind":"colref","name":"Relay","target":"third.col.far#f0c1"}` + "\n"
	chainThird = `{"id":"f001","kind":"term","name":"Faraway","status":"approved"}
{"id":"f0c1","kind":"collection","name":"Far","form":"list","members":["f001"]}
`
)

// R3: the origin of a collection reference is the register its chain ends in, from the core, and
// the detail never shows the text of the target.
func TestGlossaryColRefOriginIsTheFinalOwner(t *testing.T) {
	root := fixture(t, chainOwn, map[string]string{"ext": chainExt, "third": chainThird})
	m := walkTo(t, glossaryOn(t, root), "Chain")
	d := detailText(m)
	if !strings.Contains(d, "project third") || strings.Contains(d, "project ext") {
		t.Errorf("detail of Chain names the middle register:\n%s", d)
	}
	if got := childLabels(m.gloss.focused()); !slices.Equal(got, []string{"Faraway"}) {
		t.Errorf("Chain brings %q, want Faraway", got)
	}
}

// The pointer form `scope#id` of a target gives the project `scope`, not `scope#id`.
func TestGlossaryColRefPointerForm(t *testing.T) {
	own := strings.Replace(ownRegister, "ext.col.extcol#e0c1", "ext#e0c1", 1)
	m := walkTo(t, glossaryOn(t, glossaryFixture(t, own)), "Extcol")
	if d := detailText(m); !strings.Contains(d, "origin referenced · project ext\n") {
		t.Errorf("detail of Extcol:\n%s", d)
	}
}

// A register the host does not give is a note in the tree and in the detail of the reference; the
// rest of the tree stays.
func TestGlossaryUnmappedRegister(t *testing.T) {
	own := ownRegister + `{"id":"a00d","kind":"colref","name":"Lost","target":"gone.col.x#0c01"}
{"id":"a00e","kind":"termref","target":"gone.trm.y#0001","reach":"term"}
{"id":"a00f","kind":"collection","name":"Holds lost","form":"list","members":["a00e"]}
`
	root := fixture(t, own, map[string]string{"ext": extRegister}, "gone")
	m := glossaryOn(t, root)
	const note = "(register gone is not available)"
	for _, name := range []string{"Lost", "Holds lost"} {
		n := walkTo(t, m, name).gloss.focused()
		if got := childLabels(n); !slices.Contains(got, note) {
			t.Errorf("%s lacks the note about the missing register: %q", name, got)
		}
	}
	if d := detailText(walkTo(t, m, "Lost")); !strings.Contains(d, "register gone is not available") {
		t.Errorf("detail of Lost:\n%s", d)
	}
	if labels(m)[0] != "demo" || m.toast != nil {
		t.Errorf("rows %q, toast %+v", labels(m), m.toast)
	}
}

// A nesting cycle of collections that was written by hand ends: each collection shows below the
// other once.
func TestGlossaryNestingCycleEnds(t *testing.T) {
	own := ownRegister + `{"id":"a010","kind":"collection","name":"Ping","form":"list","members":["a011"]}
{"id":"a011","kind":"collection","name":"Pong","form":"list","members":["a010"]}
`
	m := glossaryOn(t, glossaryFixture(t, own))
	ping := walkTo(t, m, "Ping").gloss.focused()
	if got := childLabels(ping); !slices.Equal(got, []string{"Pong"}) || len(ping.children[0].children) != 0 {
		t.Errorf("below Ping: %q, below Pong: %d nodes", got, len(ping.children[0].children))
	}
}

// The search filter "all registers" reaches only under All: the other two choices list own or
// referenced terms, which an available term is not.
func TestGlossaryAllRegistersOnlyUnderAll(t *testing.T) {
	m, _ := press(glossaryModel(t), "a", "f")
	if m.gloss.f.show != showOwn {
		t.Fatalf("show = %v", m.gloss.f.show)
	}
	for _, step := range []string{"Own only", "Referenced only"} {
		if got := childLabels(lastChild(m.gloss.root)); slices.Contains(got, "Unref") {
			t.Errorf("%s with all registers lists the available term Unref: %q", step, got)
		}
		m, _ = press(m, "f")
	}
}

// tab leaves the query field of the glossary view; there is no filter bar behind it.
func TestGlossaryTabLeavesQuery(t *testing.T) {
	m, _ := press(glossaryModel(t), "/")
	if m.focus != focusQuery {
		t.Fatalf("focus = %v after /", m.focus)
	}
	for _, k := range []string{"tab", "shift+tab"} {
		next, _ := press(m, k)
		if next.focus != focusList || next.screen != screenGlossary {
			t.Errorf("after %s: focus %v, screen %v", k, next.focus, next.screen)
		}
	}
}

// esc in the query field drops text that was never applied.
func TestGlossaryEscDropsUnappliedQuery(t *testing.T) {
	m, _ := press(glossaryModel(t), "/", "third", "esc")
	if m.gloss.input.Value() != "" || m.focus != focusList {
		t.Errorf("input %q, focus %v", m.gloss.input.Value(), m.focus)
	}
	m, _ = press(glossaryModel(t), "/", "third", "enter", "/", "zz", "esc")
	if m.gloss.input.Value() != "third" {
		t.Errorf("esc leaves %q, want the applied query", m.gloss.input.Value())
	}
}

// The query finds what Set.Lookup finds: an alias, an ID, a handle; and a term of another register
// only with all registers.
func TestGlossaryQueryFindsWhatLookupFinds(t *testing.T) {
	own := ownRegister + `{"id":"a012","kind":"term","name":"Epsilon","aliases":[{"name":"Zulu"}],"summary":"Fifth.","status":"approved"}
`
	root := glossaryFixture(t, own)
	for _, c := range []struct{ query, want string }{
		{"zulu", "Epsilon"}, // alias
		{"a003", "Gamma"},   // ID, which no text of the term holds
		{"demo.trm.alpha", "Alpha"},
	} {
		m, _ := press(glossaryOn(t, root), "/", c.query, "enter")
		if got := childLabels(lastChild(m.gloss.root)); !slices.Contains(got, c.want) {
			t.Errorf("query %q lists %q, want %s", c.query, got, c.want)
		}
	}
	m, _ := press(glossaryOn(t, root), "/", "ext.trm.unref", "enter")
	if got := childLabels(lastChild(m.gloss.root)); len(got) != 0 {
		t.Errorf("an unreferenced foreign term is found without all registers: %q", got)
	}
	m, _ = press(glossaryOn(t, root), "a", "/", "ext.trm.unref", "enter")
	if got := childLabels(lastChild(m.gloss.root)); !slices.Equal(got, []string{"Unref"}) {
		t.Errorf("with all registers: %q, want Unref", got)
	}
}

// Two own term references to one term: the first by ID names the node, the children of both show.
func TestGlossaryTwoReferencesToOneTerm(t *testing.T) {
	own := ownRegister + `{"id":"a013","kind":"termref","target":"ext.trm.shared#e001","reach":"term"}
{"id":"a014","kind":"term","name":"Eta","status":"approved","parents":["a013"]}
`
	m := walkTo(t, glossaryOn(t, glossaryFixture(t, own)), "Basics", "Shared")
	n := m.gloss.focused()
	if n.ref == nil || n.ref.ID != "a005" || len(n.refs) != 2 {
		t.Errorf("ref %+v of %d refs, want a005 first of 2", n.ref, len(n.refs))
	}
	if d := detailText(m); !strings.Contains(d, "children Delta, Eta") {
		t.Errorf("children below the second reference are missed:\n%s", d)
	}
}

// A KC root lists the published terms, the set of Set.Index, and no draft.
func TestGlossaryPublishedRoot(t *testing.T) {
	root := fixture(t, "", map[string]string{"ext": extRegister})
	write(t, root+"/.okf.toml", "[published]\next = \"ext.jsonl\"\n")
	write(t, root+"/ext.jsonl", extRegister)
	m := glossaryOn(t, root)
	if m.gloss.root.label != "(published registers)" {
		t.Errorf("root label %q", m.gloss.root.label)
	}
	got := childLabels(lastChild(m.gloss.root))
	slices.Sort(got)
	if !slices.Equal(got, []string{"Brought", "Offspring", "Shared", "Unref"}) && !slices.Equal(got, []string{"Brought", "Shared", "Unref"}) {
		t.Errorf("published terms %q", got)
	}
	if slices.Contains(got, "Hidden") {
		t.Errorf("a draft is published: %q", got)
	}
}

// The collections that hold a term, which the detail shows, are the ones Set.CollectionsOf lists,
// counted once per tree and not per frame.
func TestGlossaryHoldsAgreeWithTheCore(t *testing.T) {
	m := glossaryModel(t)
	var walk func(n *gnode)
	checked := 0
	walk = func(n *gnode) {
		if n.kind == nodeTerm {
			checked++
			var want []string
			for _, c := range m.gloss.set.CollectionsOf(glossary.Hit{Record: n.rec, Register: n.reg}) {
				want = append(want, c.Name)
			}
			var got []string
			for _, c := range m.gloss.holds[tkey(n.reg, n.rec)] {
				got = append(got, c.Name)
			}
			if !slices.Equal(got, want) {
				t.Errorf("collections of %s: %q, want %q", n.label, got, want)
			}
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(m.gloss.root)
	if checked == 0 {
		t.Fatal("no term checked")
	}
}

// The glossary query field is its own: the text of the search screen survives a visit.
func TestGlossaryLeavesTheSearchQueryAlone(t *testing.T) {
	root := glossaryFixture(t, ownRegister)
	m := sized(t, nil)
	m.root = root
	m, _ = press(m, "kubernetes")
	next, _ := m.openGlossary()
	m = next.(model)
	m, _ = press(m, "/", "third", "enter", "b")
	if m.screen != screenSearch || m.query.Value() != "kubernetes" {
		t.Errorf("screen %v, search query %q", m.screen, m.query.Value())
	}
	if m.gloss.f.query != "third" {
		t.Errorf("the glossary query is %q", m.gloss.f.query)
	}
}

// Closing a node is no key at the root, so the footer does not offer it there.
func TestGlossaryFooterCloseNotAtRoot(t *testing.T) {
	m := glossaryModel(t)
	m.gloss.open["root"] = false
	m = m.reflowGlossary()
	if slices.ContainsFunc(m.glossaryFooter(), func(b keybind.Binding) bool { return b.Help().Desc == keys.NodeClose.Help().Desc }) {
		t.Error("the footer offers to close the closed root")
	}
	m, _ = press(m, "l", "j")
	if !slices.ContainsFunc(m.glossaryFooter(), func(b keybind.Binding) bool { return b.Help().Desc == keys.NodeClose.Help().Desc }) {
		t.Error("the footer does not offer to close a node below the root")
	}
}
