package tui

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// The own register of the fixture: terms Alpha (parent of Beta), Gamma (a draft, in no collection),
// Delta (below the term reference Shared), the reference Shared to the term of project ext, the
// collections Basics (Alpha, Shared) and Outer (holds Basics), the collection reference Extcol.
const ownRegister = `{"id":"a001","kind":"term","name":"Alpha","summary":"First letter.","status":"approved"}
{"id":"a002","kind":"term","name":"Beta","summary":"Second letter.","status":"approved","parents":["a001"]}
{"id":"a003","kind":"term","name":"Gamma","summary":"Third letter.","status":"draft"}
{"id":"a004","kind":"term","name":"Delta","summary":"Own child of a foreign term.","status":"approved","parents":["a005"]}
{"id":"a005","kind":"termref","target":"ext.trm.shared#e001","reach":"term"}
{"id":"a006","kind":"collection","name":"Basics","summary":"The basics.","form":"list","members":["a001","a005"]}
{"id":"a007","kind":"collection","name":"Outer","form":"list","members":["a006"]}
{"id":"a008","kind":"colref","name":"Extcol","target":"ext.col.extcol#e0c1"}
`

// The register of the included project ext: Shared (referenced by the own register), Unref (in no
// reference), Hidden (a draft) and the collection Extcol, which the own register references: it
// brings Brought, and Hidden stays out as a draft.
const extRegister = `{"id":"e001","kind":"term","name":"Shared","summary":"Used by two projects.","status":"approved"}
{"id":"e002","kind":"term","name":"Unref","summary":"Nobody references it.","status":"approved"}
{"id":"e003","kind":"term","name":"Hidden","summary":"A foreign draft.","status":"draft"}
{"id":"e0c1","kind":"collection","name":"Extcol","form":"list","members":["e004","e003"]}
{"id":"e004","kind":"term","name":"Brought","summary":"Brought by a collection reference.","status":"approved"}
{"id":"e005","kind":"term","name":"Offspring","summary":"Child of Brought.","status":"approved","parents":["e004"]}
`

// glossaryFixture writes the own project and the included project ext, points the user config at
// ext and returns the root of the own project.
func glossaryFixture(t *testing.T, own string) string {
	return fixture(t, own, map[string]string{"ext": extRegister})
}

// fixture is fixtureIn a temporary directory.
func fixture(t *testing.T, own string, registers map[string]string, unmapped ...string) string {
	t.Helper()
	return fixtureIn(t, t.TempDir(), own, registers, unmapped...)
}

// fixtureIn writes the own project, which includes every scope of registers and of unmapped, and the
// registers (each mapped in the user config) under dir; the scopes of unmapped have no entry in the
// config. It returns the root of the own project, dir/own; the user config is dir/config.
func fixtureIn(t *testing.T, dir, own string, registers map[string]string, unmapped ...string) string {
	t.Helper()
	root := filepath.Join(dir, "own")
	include, mapping := []string{}, ""
	for scope, content := range registers {
		path := filepath.Join(dir, scope, "register.jsonl")
		write(t, path, content)
		write(t, filepath.Join(dir, scope, ".okf.toml"), "[register]\nscope = "+strconv.Quote(scope)+"\nfile = \"register.jsonl\"\n")
		include = append(include, strconv.Quote(scope))
		mapping += scope + " = " + strconv.Quote(path) + "\n"
	}
	for _, scope := range unmapped {
		include = append(include, strconv.Quote(scope))
	}
	write(t, filepath.Join(root, ".okf.toml"), "[register]\nscope = \"demo\"\nfile = \"register.jsonl\"\ninclude = ["+strings.Join(include, ", ")+"]\n")
	write(t, filepath.Join(root, "register.jsonl"), own)
	write(t, filepath.Join(dir, "config", "okf", "config.toml"), "[registers]\n"+mapping)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	return root
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// glossaryOn is the glossary view on the root, at the golden size.
func glossaryOn(t *testing.T, root string) model {
	t.Helper()
	set, err := glossary.OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	return sized(t, nil).showGlossary(set)
}

// glossaryModel is the glossary view on the fixture at the golden size. The header shows testRoot,
// so the frames do not hold the temporary directory.
func glossaryModel(t *testing.T) model {
	t.Helper()
	return glossaryOn(t, glossaryFixture(t, ownRegister))
}

// labels are the visible rows as "<indent>label".
func labels(m model) []string {
	var out []string
	for _, r := range m.gloss.rows {
		out = append(out, strings.Repeat(" ", r.depth)+r.n.label)
	}
	return out
}

// walkTo opens every node on the path of labels below the root and puts the cursor on the last.
func walkTo(t *testing.T, m model, path ...string) model {
	t.Helper()
	n := m.gloss.root
	for _, label := range path {
		m.gloss.open[n.key] = true
		i := slices.IndexFunc(n.children, func(c *gnode) bool { return c.label == label })
		if i < 0 {
			t.Fatalf("no node %q below %q; children: %v", label, n.label, childLabels(n))
		}
		n = n.children[i]
	}
	m = m.reflowGlossary()
	i := slices.IndexFunc(m.gloss.rows, func(r grow) bool { return r.n == n })
	if i < 0 {
		t.Fatalf("node %q is not visible", n.label)
	}
	m.gloss.cursor = i
	return m
}

// lastChild is the last child of n: "Hierarchy (all terms)" for the root.
func lastChild(n *gnode) *gnode { return n.children[len(n.children)-1] }

func childLabels(n *gnode) []string {
	var out []string
	for _, c := range n.children {
		out = append(out, c.label)
	}
	return out
}

// detailText is the cards of the detail pane as text at width cardStackW-1 (the cards of a row stacked): the
// frames gone, each line trimmed, runs of blanks (the label column) collapsed to one, empty lines
// dropped. A card reads as its label line, then its content lines.
func detailText(m model) string {
	var out []string
	for _, l := range m.glossaryCards(cardStackW-1, 1000) {
		l = strings.TrimSpace(regexp.MustCompile(`[─│╭╮╰╯ ]+`).ReplaceAllString(l, " "))
		if l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// Criteria 1, 2, 5, 8: the own project is the first and only root; its children are the own
// collections, then the node "Hierarchy (all terms)" as the last; no node for project ext.
func TestGlossaryRootAndChildren(t *testing.T) {
	m := glossaryModel(t)
	if got := labels(m); !slices.Equal(got, []string{"demo", " Basics", " Outer", " Extcol", " Hierarchy (all terms)"}) {
		t.Fatalf("rows = %q", got)
	}
	if m.gloss.root.kind != nodeRoot {
		t.Errorf("first node kind = %v, want the root", m.gloss.root.kind)
	}
	m = walkTo(t, m, "Hierarchy (all terms)")
	m.gloss.open[m.gloss.root.key] = true
	var every func(n *gnode)
	every = func(n *gnode) {
		if n != m.gloss.root && (n.kind == nodeRoot || n.label == "ext") {
			t.Errorf("node %q stands for an included project", n.label)
		}
		for _, c := range n.children {
			every(c)
		}
	}
	every(m.gloss.root)
}

// Criteria 3, 4, 7: a collection lists its members and, below them, the descendants as inherited;
// a term reference shows at its place with the own child below it; a term shows its own parents
// apart from its collections.
func TestGlossaryCollectionMembersAndInherited(t *testing.T) {
	m := glossaryModel(t)
	m = walkTo(t, m, "Basics", "Alpha", "Beta")
	if got := labels(m); !slices.Equal(got, []string{"demo", " Basics", "  Alpha", "   Beta", "  Shared", " Outer", " Extcol", " Hierarchy (all terms)"}) {
		t.Fatalf("rows = %q", got)
	}
	beta := m.gloss.focused()
	if !beta.inherited {
		t.Error("Beta is a descendant of the member Alpha: inherited membership")
	}
	if alpha := m.gloss.rows[2].n; alpha.inherited {
		t.Error("Alpha is a member, not inherited")
	}
	d := detailText(m)
	for _, want := range []string{"Parents Alpha", "Collections Basics (inherited)\nOuter (inherited)", "membership inherited via Alpha"} {
		if !strings.Contains(d, want) {
			t.Errorf("detail of Beta lacks %q:\n%s", want, d)
		}
	}
	if own := walkTo(t, m, "Basics", "Alpha"); strings.Contains(detailText(own), "membership") {
		t.Error("a member of the collection shows a membership line")
	}
	m = walkTo(t, m, "Basics", "Shared", "Delta")
	shared := m.gloss.rows[slices.IndexFunc(m.gloss.rows, func(r grow) bool { return r.n.label == "Shared" })].n
	if shared.ref == nil || shared.ref.Kind != glossary.KindTermRef {
		t.Errorf("Shared stands without its term reference: %+v", shared)
	}
	if got := childLabels(shared); !slices.Equal(got, []string{"Delta"}) {
		t.Errorf("own children below Shared = %q, want Delta", got)
	}
}

// The Collections line of the Relations card marks a membership that is not direct with the plain
// suffix " (inherited)": the nested collection Outer, the collection a parent stands in, the
// collection reference that brings a foreign term. A collection that lists the term (or an own
// reference to it) shows bare. The suffix is text, so it reads with no colour.
func TestGlossaryCollectionsMarkIndirectMemberships(t *testing.T) {
	m := glossaryModel(t)
	for _, c := range []struct {
		path []string
		want string
	}{
		{[]string{"Basics", "Alpha"}, "Collections Basics\nOuter (inherited)"},
		{[]string{"Basics", "Alpha", "Beta"}, "Collections Basics (inherited)\nOuter (inherited)"},
		{[]string{"Basics", "Shared"}, "Collections Basics\nOuter (inherited)"},
		{[]string{"Extcol", "Brought"}, "Collections Extcol (inherited)"},
	} {
		if d := detailText(walkTo(t, m, c.path...)); !strings.Contains(d, c.want+"\n") {
			t.Errorf("detail of %v lacks %q:\n%s", c.path, c.want, d)
		}
	}
}

// Criterion 6: a term in no collection stands under "Hierarchy (all terms)", with its place in the
// parent tree.
func TestGlossaryHierarchyHoldsAllTerms(t *testing.T) {
	m := glossaryModel(t)
	m = walkTo(t, m, "Hierarchy (all terms)")
	m.gloss.open["root/hierarchy"] = true
	m = m.reflowGlossary()
	got := labels(m)[4:]
	want := []string{"  Alpha", "  Gamma", "  Shared"}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("hierarchy lacks %q: %q", w, got)
		}
	}
	h := lastChild(m.gloss.root)
	alpha := h.children[0]
	if alpha.label != "Alpha" || !slices.Equal(childLabels(alpha), []string{"Beta"}) {
		t.Errorf("Alpha's branch = %q, want Beta below it", childLabels(alpha))
	}
}

// A collection reference stands as a child of the root with the terms its origin collection brings,
// no foreign draft among them; the detail names the origin project, the Details title the lock.
func TestGlossaryCollectionReference(t *testing.T) {
	m := glossaryModel(t)
	m = walkTo(t, m, "Extcol", "Brought")
	ref := m.gloss.root.children[2]
	if ref.kind != nodeColRef || ref.label != "Extcol" {
		t.Fatalf("third child of the root = %+v, want the collection reference Extcol", ref)
	}
	if got := childLabels(ref); !slices.Equal(got, []string{"Brought"}) {
		t.Errorf("Extcol brings %q, want Brought (Offspring nested below it) and no draft", got)
	}
	if got := childLabels(ref.children[0]); !slices.Equal(got, []string{"Offspring"}) {
		t.Errorf("below Brought: %q, want Offspring", got)
	} else if !ref.children[0].children[0].inherited || ref.children[0].inherited {
		t.Error("Brought is a member of the origin collection, Offspring is inherited")
	}
	// the origin word is the one the core gives: a term that only a collection reference brings is available
	if d := detailText(m); strings.Contains(d, "via collection") {
		t.Errorf("an available term has no via line:\n%s", d)
	}
	if d := detailText(m); !strings.Contains(d, "available · project ext") || m.lockReason(m.gloss.focused()) != "read-only · term of project ext" || !strings.Contains(d, "stands under collection reference Extcol") {
		t.Errorf("detail of Brought:\n%s", d)
	}
	m = walkTo(t, m, "Extcol")
	if d := detailText(m); !strings.Contains(d, "origin referenced · project ext") || m.lockReason(m.gloss.focused()) != "read-only · collection reference" || !strings.Contains(d, "Terms\n2") {
		t.Errorf("detail of Extcol:\n%s", d)
	}
}

// R6: a tree row holds the open marker and the name and nothing after it: no kind and no count
// (`own project`, `collection · 5`, `reference · 3`), no origin, no `draft` or `inherited`; the
// kind is the badge of the detail pane.
func TestGlossaryTreeRowsEndWithTheName(t *testing.T) {
	m := glossaryModel(t)
	var open func(n *gnode)
	open = func(n *gnode) {
		m.gloss.open[n.key] = true
		for _, c := range n.children {
			open(c)
		}
	}
	open(m.gloss.root)
	m = m.reflowGlossary()
	for _, r := range m.gloss.rows {
		row := m.treeRow(r, 200)
		if !strings.HasSuffix(row, r.n.label) || strings.Trim(strings.TrimSuffix(row, r.n.label), " +-↳") != "" {
			t.Errorf("row %q: want only indent, marker and the name %q", row, r.n.label)
		}
	}
}

// Criterion 9: the detail of a referenced term names its origin project, the title of the Details
// pane the lock; no toast says so.
func TestGlossaryReferencedTermShowsOriginAndLock(t *testing.T) {
	m := glossaryModel(t)
	m = walkTo(t, m, "Basics", "Shared")
	d := detailText(m)
	for _, want := range []string{"origin", "referenced · project ext", "Children Delta"} {
		if !strings.Contains(d, want) {
			t.Errorf("detail of Shared lacks %q:\n%s", want, d)
		}
	}
	if pane := ansi.Strip(m.glossaryDetail(80, 40)); !strings.Contains(pane, "Details · read-only · term of project ext") {
		t.Errorf("Details title lacks the lock:\n%s", pane)
	}
	if m.toast != nil {
		t.Errorf("a toast shows: %+v", m.toast)
	}
	if own := walkTo(t, m, "Basics", "Alpha"); strings.Contains(ansi.Strip(own.glossaryDetail(80, 40)), "read-only") {
		t.Error("an own term shows a lock")
	}
}

// Criterion 10: the filter steps All, Own only, Referenced and changes the listed terms.
func TestGlossaryFilterShow(t *testing.T) {
	m := glossaryModel(t)
	termsOf := func(m model) []string {
		var out []string
		var walk func(n *gnode)
		walk = func(n *gnode) {
			if n.kind == nodeTerm && strings.HasPrefix(n.key, "root/hierarchy") {
				out = append(out, n.label)
			}
			for _, c := range n.children {
				walk(c)
			}
		}
		walk(m.gloss.root)
		slices.Sort(out)
		return out
	}
	if got := termsOf(m); !slices.Equal(got, []string{"Alpha", "Beta", "Delta", "Gamma", "Shared"}) {
		t.Fatalf("All lists %q", got)
	}
	m = pickFilter(m, glossShowField, 1)
	if got := termsOf(m); !slices.Equal(got, []string{"Alpha", "Beta", "Delta", "Gamma"}) || !strings.Contains(m.View(), "Own only") {
		t.Errorf("Own only lists %q", got)
	}
	m = pickFilter(m, glossShowField, 1)
	if got := termsOf(m); !slices.Equal(got, []string{"Shared"}) || !strings.Contains(m.View(), "Referenced") {
		t.Errorf("Referenced lists %q", got)
	}
	m, _ = press(m, "X")
	if got := termsOf(m); len(got) != 5 || m.gloss.f.show != showAll {
		t.Errorf("X resets the filter to All, lists %q", got)
	}
}

// Criteria 11, 12: foreign unreferenced terms show only with the search filter "all registers",
// and never a foreign draft.
func TestGlossaryFilterRegisters(t *testing.T) {
	m := glossaryModel(t)
	hierarchy := func(m model) []string { return childLabels(lastChild(m.gloss.root)) }
	if got := hierarchy(m); slices.Contains(got, "Unref") {
		t.Fatalf("Unref shows without the filter: %q", got)
	}
	m = pickFilter(m, glossRegistersField, 1)
	got := hierarchy(m)
	if !slices.Contains(got, "Unref") {
		t.Errorf("Unref is not listed with all registers: %q", got)
	}
	if slices.Contains(got, "Hidden") {
		t.Errorf("a foreign draft is listed: %q", got)
	}
	if !slices.Contains(got, "Brought") { // the core says available: only a term reference makes it referenced
		t.Errorf("a term only a collection reference brings is not listed with all registers: %q", got)
	}
	m = walkTo(t, m, "Hierarchy (all terms)", "Unref")
	if d := detailText(m); !strings.Contains(d, "available · project ext") || m.lockReason(m.gloss.focused()) == "" {
		t.Errorf("detail of Unref:\n%s", d)
	}
	m = pickFilter(m, glossRegistersField, -1)
	if got := hierarchy(m); slices.Contains(got, "Unref") {
		t.Errorf("Unref stays after the filter is unset: %q", got)
	}
}

// The query field keeps the terms whose name, alias or summary holds the text.
func TestGlossaryQuery(t *testing.T) {
	m := glossaryModel(t)
	m, _ = press(m, "/")
	m, _ = press(m, "third", "enter")
	h := lastChild(m.gloss.root)
	if got := childLabels(h); !slices.Equal(got, []string{"Gamma"}) {
		t.Errorf("query third lists %q", got)
	}
	if m.focus != focusList {
		t.Error("enter leaves the query field")
	}
}

// Criterion 13: no queue of the old model: no candidate, usage or undiscussed list and no filter on
// the statuses gilt and überholt, in the commands, the key help, the filter bar and the frames.
func TestGlossaryOffersNoOldModelQueues(t *testing.T) {
	var texts []string
	for _, c := range paletteCommands() {
		texts = append(texts, c.name)
	}
	for _, g := range keys.helpGroups() {
		texts = append(texts, g.title)
		for _, b := range g.bindings {
			texts = append(texts, b.Help().Desc)
		}
	}
	m := glossaryModel(t)
	texts = append(texts, m.View(), m.glossaryFilterBar(100), strings.Join(showLabels[:], " "))
	for _, text := range texts {
		low := strings.ToLower(text)
		for _, banned := range []string{"candidate", "usage", "undiscussed", "gilt", "überholt"} {
			if strings.Contains(low, banned) {
				t.Errorf("%q offers %q", text, banned)
			}
		}
	}
}

// Criterion 14: the view reads the register in process; it works with no okf binary on PATH.
func TestGlossaryReadsInProcess(t *testing.T) {
	root := glossaryFixture(t, ownRegister)
	t.Setenv("PATH", "")
	m := newModel(root, defaultSettings(), nil)
	next, _ := m.Update(tea.WindowSizeMsg{Width: goldenWidth, Height: goldenHeight})
	m = next.(model)
	next, cmd := m.openGlossary()
	m = next.(model)
	if cmd != nil || m.toast != nil || m.screen != screenGlossary {
		t.Fatalf("open: screen %v, toast %+v", m.screen, m.toast)
	}
	if got := labels(m); got[0] != "demo" || len(got) != 5 {
		t.Errorf("rows = %q", got)
	}
}

// A root without a register opens the view with its note instead of a toast.
func TestGlossaryOpenWithoutRegister(t *testing.T) {
	m := newModel(t.TempDir(), defaultSettings(), nil)
	next, _ := m.Update(tea.WindowSizeMsg{Width: goldenWidth, Height: goldenHeight})
	next, _ = next.(model).openGlossary()
	m = next.(model)
	if m.screen != screenGlossary || !strings.Contains(detailText(m), "no register declared") {
		t.Errorf("screen %v, detail:\n%s", m.screen, detailText(m))
	}
}

// The command center opens the view; b leaves it.
func TestGlossaryOpensFromPalette(t *testing.T) {
	root := glossaryFixture(t, ownRegister)
	m := newModel(root, defaultSettings(), nil)
	next, _ := m.Update(tea.WindowSizeMsg{Width: goldenWidth, Height: goldenHeight})
	m = next.(model)
	m, _ = press(m, "ctrl+k")
	m, _ = press(m, "glossary", "enter")
	if m.screen != screenGlossary {
		t.Fatalf("screen = %v after view: glossary", m.screen)
	}
	m, _ = press(m, "esc")
	if m.screen != screenSearch {
		t.Errorf("screen = %v after esc", m.screen)
	}
}

// Key handling: right opens, left closes an open node and does nothing on a closed one, enter toggles.
func TestGlossaryNodeKeys(t *testing.T) {
	m := glossaryModel(t)
	m, _ = press(m, "j", "l") // Basics opens
	if got := labels(m); len(got) != 7 {
		t.Fatalf("rows after open = %q", got)
	}
	m, _ = press(m, "h")
	if got := labels(m); len(got) != 5 {
		t.Fatalf("rows after close = %q", got)
	}
	m, _ = press(m, "h")
	if m.gloss.cursor != 1 || len(labels(m)) != 5 {
		t.Errorf("cursor = %d, rows %q: h on a closed node must do nothing", m.gloss.cursor, labels(m))
	}
	m, _ = press(m, "enter")
	if got := labels(m); len(got) != 7 {
		t.Errorf("rows after enter = %q", got)
	}
}

// Goldens: the tree with the nested collection open, the detail of an inherited term, the detail of
// a referenced term, the filters.
func TestGlossaryGoldens(t *testing.T) {
	m := glossaryModel(t)
	assertGolden(t, "glossary-root", m)
	assertGolden(t, "glossary-colref", walkTo(t, m, "Extcol", "Brought"))

	tree := walkTo(t, m, "Basics", "Shared", "Delta")
	tree = walkTo(t, tree, "Outer", "Basics", "Alpha", "Beta")
	assertGolden(t, "glossary-tree", tree)

	assertGolden(t, "glossary-inherited-detail", walkTo(t, m, "Basics", "Alpha", "Beta"))
	assertGolden(t, "glossary-referenced-detail", walkTo(t, m, "Basics", "Shared"))
	assertGolden(t, "glossary-term-detail", walkTo(t, m, "Basics", "Alpha"))
	assertGolden(t, "glossary-collection-detail", walkTo(t, m, "Basics"))

	hier := walkTo(t, m, "Hierarchy (all terms)")
	hier.gloss.open["root/hierarchy"] = true
	filtered := pickFilter(hier, glossShowField, 2)
	assertGolden(t, "glossary-filter-referenced", filtered)
	all := pickFilter(hier, glossRegistersField, 1)
	assertGolden(t, "glossary-all-registers", walkTo(t, all, "Hierarchy (all terms)", "Unref"))
}

// hasColour reports whether s sets the foreground (ground 38) or background (48) to hex in true
// colour; lipgloss rounds a channel by one at times, so a channel may differ by 1.
func hasColour(s, ground, hex string) bool {
	v, _ := strconv.ParseUint(hex[1:], 16, 32)
	want := [3]int{int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff)}
	for _, m := range regexp.MustCompile(ground+`;2;(\d+);(\d+);(\d+)`).FindAllStringSubmatch(s, -1) {
		ok := true
		for i := range want {
			got, _ := strconv.Atoi(m[i+1])
			ok = ok && got-want[i] >= -1 && got-want[i] <= 1
		}
		if ok {
			return true
		}
	}
	return false
}

// The badge of each kind has a colour of its own, and a status the colour of its status, from the
// active flavour: on latte too, where the status tones differ from mocha.
func TestGlossaryBadgeAndStatusColoursFollowTheFlavour(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	defer func() { p, _ := theme.ByName("mocha"); theme.Apply(p) }()
	for _, flavour := range []string{"mocha", "latte"} {
		p, _ := theme.ByName(flavour)
		theme.Apply(p)
		seen := map[string]string{}
		for kind, tone := range map[string]string{"project": "mauve", "collection": "blue", "term": "teal", "reference": "pink"} {
			badge := kindBadge(kind)
			if !hasColour(badge, "48", p.Hex(tone)) {
				t.Errorf("%s badge %q lacks the background of %s %s", flavour, kind, tone, p.Hex(tone))
			}
			if other, dup := seen[tone]; dup {
				t.Errorf("%s: %s and %s share a colour", flavour, kind, other)
			}
			seen[tone] = kind
		}
		for status, tone := range map[string]string{"approved": "green", "draft": "yellow", "removed": "overlay0"} {
			want := p.Hex(tone)
			if darker := string(theme.ToneText(tone)); flavour == "latte" && tone != "overlay0" {
				if darker == want {
					t.Errorf("latte status %q keeps the tone %s: it does not read on the latte base", status, want)
				}
				want = darker // the contrast of the shade is guarded in the theme package
			}
			if text := statusText(status); !hasColour(text, "38", want) {
				t.Errorf("%s status %q = %q, want the colour %s", flavour, status, text, want)
			}
		}
	}
}
