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
	if !strings.Contains(d, "origin available · project third") || strings.Contains(d, "project ext") {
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
func TestGlossaryRegistersFilterOnlyUnderAll(t *testing.T) {
	m := pickFilter(pickFilter(glossaryModel(t), glossRegistersField, 1), glossShowField, 1)
	if m.gloss.f.show != showOwn {
		t.Fatalf("show = %v", m.gloss.f.show)
	}
	for _, step := range []string{"Own only", "Referenced only"} {
		if got := childLabels(lastChild(m.gloss.root)); slices.Contains(got, "Unref") {
			t.Errorf("%s with all registers lists the available term Unref: %q", step, got)
		}
		m = pickFilter(m, glossShowField, 1)
	}
}

// tab in the query field of the glossary view steps to the filter bar, shift+tab back to the tree
// (the root has no card fields).
func TestGlossaryTabLeavesQuery(t *testing.T) {
	m, _ := press(glossaryModel(t), "/")
	if m.focus != focusQuery {
		t.Fatalf("focus = %v after /", m.focus)
	}
	if next, _ := press(m, "tab"); next.focus != focusFilter || next.gloss.ffield != glossShowField {
		t.Errorf("after tab: focus %v, field %d", next.focus, next.gloss.ffield)
	}
	if next, _ := press(m, "shift+tab"); next.focus != focusList || next.screen != screenGlossary {
		t.Errorf("after shift+tab: focus %v, screen %v", next.focus, next.screen)
	}
}

// pickFilter chooses a value of the glossary filter field (glossShowField, glossRegistersField) as
// the user does: f, the field, enter, steps down the menu (up for a negative count), enter, esc.
func pickFilter(m model, field, steps int) model {
	ks := []string{"f"}
	if field == glossRegistersField {
		ks = append(ks, "right")
	}
	ks = append(ks, "enter")
	for ; steps > 0; steps-- {
		ks = append(ks, "down")
	}
	for ; steps < 0; steps++ {
		ks = append(ks, "up")
	}
	m, _ = press(m, append(ks, "enter", "esc")...)
	return m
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
	m, _ = press(pickFilter(glossaryOn(t, root), glossRegistersField, 1), "/", "ext.trm.unref", "enter")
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
	if d := detailText(m); !strings.Contains(d, "Children Delta\nEta") {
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
	if !slices.Equal(got, []string{"Brought", "Shared", "Unref"}) {
		t.Errorf("published terms %q, want the roots Brought, Shared, Unref", got)
	}
	if kids := childLabels(lastChild(m.gloss.root).children[slices.Index(childLabels(lastChild(m.gloss.root)), "Brought")]); !slices.Equal(kids, []string{"Offspring"}) {
		t.Errorf("below Brought: %q, want Offspring", kids)
	}
	if slices.Contains(got, "Hidden") {
		t.Errorf("a draft is published: %q", got)
	}
}

// The collections that hold a term, which the detail shows, are the ones Set.CollectionsOf lists,
// counted once per tree and not per frame.
func TestGlossaryHoldsAgreeWithTheCore(t *testing.T) {
	for _, keys := range [][]string{nil, {"f", "enter", "down", "enter", "esc"}, {"f", "enter", "down", "down", "enter", "esc"},
		{"f", "right", "enter", "down", "enter", "esc"}, {"/", "a", "enter"}} {
		m, _ := press(glossaryModel(t), keys...)
		checked := 0
		var walk func(n *gnode)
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
					t.Errorf("after %q: collections of %s: %q, want %q", keys, n.label, got, want)
				}
			}
			for _, c := range n.children {
				walk(c)
			}
		}
		walk(m.gloss.root)
		if checked == 0 && len(keys) < 2 {
			t.Fatalf("after %q: no term checked", keys)
		}
		// the map is the core's answer for every term, not only for the terms the filter lists
		regs := append([]*glossary.Register{m.gloss.set.Own}, m.gloss.set.Others...)
		for _, reg := range regs {
			for i := range reg.Records {
				rec := &reg.Records[i]
				if rec.Kind != glossary.KindTerm {
					continue
				}
				want := m.gloss.set.CollectionsOf(glossary.Hit{Record: rec, Register: reg})
				if got := m.gloss.holds[tkey(reg, rec)]; !slices.Equal(got, want) {
					t.Errorf("after %q: holds of %s = %d collections, core says %d", keys, rec.Name, len(got), len(want))
				}
			}
		}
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

// Members of the origin collection stand plain, also when they sit in a collection nested in it or
// in one that a collection reference of the origin reaches; only their descendants are inherited.
func TestGlossaryColRefMembersThroughNesting(t *testing.T) {
	own := ownRegister + `{"id":"a020","kind":"colref","name":"Deepref","target":"ext.col.outerx#e0c4"}
`
	ext := extRegister + `{"id":"e006","kind":"term","name":"Innerterm","status":"approved"}
{"id":"e007","kind":"term","name":"Innerchild","status":"approved","parents":["e006"]}
{"id":"e0c3","kind":"collection","name":"Inner","form":"list","members":["e006"]}
{"id":"e0c5","kind":"colref","name":"Hop","target":"third.col.far#f0c1"}
{"id":"e0c4","kind":"collection","name":"Outerx","form":"list","members":["e0c3","e0c5"]}
`
	root := fixture(t, own, map[string]string{"ext": ext, "third": chainThird})
	deep := walkTo(t, glossaryOn(t, root), "Deepref").gloss.focused()
	byLabel := func(nodes []*gnode, label string) *gnode {
		i := slices.IndexFunc(nodes, func(n *gnode) bool { return n.label == label })
		if i < 0 {
			t.Fatalf("no %q among %q", label, labelsOf(nodes))
		}
		return nodes[i]
	}
	inner := byLabel(deep.children, "Innerterm") // member of a collection nested in the origin
	if inner.inherited {
		t.Error("Innerterm is a member of a nested collection of the origin: plain")
	}
	if child := byLabel(inner.children, "Innerchild"); !child.inherited {
		t.Error("Innerchild is a descendant: inherited")
	}
	if far := byLabel(deep.children, "Faraway"); far.inherited { // member behind a collection reference of the origin
		t.Error("Faraway is a member of a collection the origin reaches by a reference: plain")
	}
}

func labelsOf(nodes []*gnode) []string {
	var out []string
	for _, n := range nodes {
		out = append(out, n.label)
	}
	return out
}

// A new search screen: the field of the glossary loses the focus when the command center leaves
// the view, so typing goes to the search field again after `/`, and no text is lost to a dead field.
func TestGlossaryLeavingByPaletteReleasesTheField(t *testing.T) {
	m, _ := press(glossaryModel(t), "/", "ctrl+k")
	m, _ = press(m, "view: search", "enter")
	if m.screen != screenSearch || m.focus != focusList {
		t.Fatalf("screen %v, focus %v; want the search screen with the list focused", m.screen, m.focus)
	}
	m, _ = press(m, "/", "kube")
	if m.query.Value() != "kube" {
		t.Errorf("search field %q after typing", m.query.Value())
	}
}

// Text typed into the glossary field and never applied does not return when the view opens again.
func TestGlossaryReopenDropsUnappliedText(t *testing.T) {
	root := glossaryFixture(t, ownRegister)
	m := glossaryOn(t, root)
	m, _ = press(m, "/", "draft text", "tab", "b")
	next, _ := m.openGlossary()
	m = next.(model)
	if m.gloss.input.Value() != "" {
		t.Errorf("the field shows %q on reopening, want the applied query", m.gloss.input.Value())
	}
}

// The search spinner belongs to the search screen: a running search shows none in the glossary box.
func TestGlossaryBoxHasNoSearchSpinner(t *testing.T) {
	m := glossaryModel(t)
	m.search.running = true
	if strings.Contains(m.View(), "searching") {
		t.Error("the glossary query box shows the search spinner")
	}
}
