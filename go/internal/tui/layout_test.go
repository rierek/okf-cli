package tui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// longTreeName is a term name wider than the narrow tree and narrower than the wide one at 120 columns.
const longTreeName = "Alpha with a rather long name that the narrow tree must cut"

// layoutModel is the cards fixture at 120×40 with the cursor on the term with the long name.
func layoutModel(t *testing.T) model {
	t.Helper()
	reg := strings.ReplaceAll(cardsRegister, `"name":"Alpha"`, `"name":"`+longTreeName+`"`)
	next, _ := glossaryOn(t, glossaryFixture(t, reg)).Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return walkTo(t, next.(model), "Basics", longTreeName)
}

// v steps forward through the three layouts and V back; the node under the cursor stays.
func TestGlossaryLayoutRingKeepsSelection(t *testing.T) {
	m := layoutModel(t)
	cursor := m.gloss.cursor
	for _, step := range []struct {
		key  string
		want layoutMode
	}{{"v", layoutDetail}, {"v", layoutWide}, {"v", layoutSplit}, {"V", layoutWide}, {"V", layoutDetail}} {
		m, _ = press(m, step.key)
		if m.layout != step.want || m.gloss.cursor != cursor {
			t.Fatalf("after %s: layout %d cursor %d, want layout %d cursor %d", step.key, m.layout, m.gloss.cursor, step.want, cursor)
		}
	}
	if cw, _ := m.glossaryDetailSize(); cw != 116 || strings.Contains(ansi.Strip(m.View()), "╭─ Glossary") {
		t.Errorf("cards full screen: cards %d cells of 116, or the tree still shows:\n%s", cw, ansi.Strip(m.View()))
	}
}

// The narrow tree cuts the long name with "…", the wide tree shows it whole; the narrow card pane
// stacks row cards, the wide one does not.
func TestGlossaryLayoutTreeAndCardWidths(t *testing.T) {
	m := layoutModel(t)
	narrow := ansi.Strip(m.View())
	if strings.Contains(narrow, "+ "+longTreeName) || !strings.Contains(narrow, "+ Alpha with a rather lo") || !strings.Contains(narrow, "…") {
		t.Errorf("narrow tree does not cut the long name with …:\n%s", narrow)
	}
	m, _ = press(m, "V")
	if wide := ansi.Strip(m.View()); !strings.Contains(wide, "+ "+longTreeName+" ") {
		t.Errorf("wide tree cuts the long name:\n%s", wide)
	}
	if dw, _ := m.glossaryDetailSize(); dw >= cardStackW {
		t.Errorf("card pane in the wide-tree layout is %d cells, want a stacking width", dw)
	}
	m, _ = press(m, "v")
	if lw, _ := m.layout.widths(118); lw != func() int { l, _ := splitWidths(118); return l }() {
		t.Errorf("narrow tree is %d cells, want the width of the search results", lw)
	}
	if dw, _ := m.glossaryDetailSize(); dw < cardStackW {
		t.Errorf("card pane in the narrow-tree layout is %d cells, want rows side by side", dw)
	}
}

// pgdn in each layout scrolls to the bottom of the last card: the bound follows the pane width.
func TestGlossaryLayoutScrollBound(t *testing.T) {
	m := layoutModel(t)
	for range layoutCount {
		for range 30 {
			next, _ := m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
			m = next.(model)
		}
		cw, ch := m.glossaryDetailSize()
		cards := m.glossaryCards(cw, ch)
		if want := max(len(cards)-ch, 0); m.gloss.scroll != want {
			t.Errorf("layout %d: scroll %d, want %d", m.layout, m.gloss.scroll, want)
		}
		m, _ = press(m, "v")
	}
}

// Frames of the three layouts at 120 columns.
func TestGlossaryLayoutGoldens(t *testing.T) {
	m := layoutModel(t)
	for _, name := range []string{"tree-narrow", "cards-full", "tree-wide"} {
		assertGolden(t, "glossary-layout-"+name, m)
		m, _ = press(m, "v")
	}
}

// The command center's layout commands step the shared ring in the current view and stay there.
func TestLayoutCommands(t *testing.T) {
	m := layoutModel(t)
	run := func(name string) {
		i := slices.IndexFunc(paletteCommands(), func(c command) bool { return c.name == name })
		next, _ := paletteCommands()[i].run(m)
		m = next.(model)
	}
	run("previous: layout")
	if m.screen != screenGlossary || m.layout != layoutWide {
		t.Fatalf("previous: layout: screen %v, layout %d", m.screen, m.layout)
	}
	run("next: layout")
	if m.screen != screenGlossary || m.layout != layoutSplit {
		t.Errorf("next: layout: screen %v, layout %d", m.screen, m.layout)
	}
	m, _ = press(m, "/") // the query field takes the key as text: the command still steps the ring
	run("next: layout")
	if m.layout != layoutDetail || m.focus == focusQuery {
		t.Errorf("next: layout from the query field: layout %d, focus %v", m.layout, m.focus)
	}
}

// layoutViews are the three views that share the layout ring, each with its list focused.
func layoutViews(t *testing.T) map[string]model {
	t.Helper()
	buf := feed(searchedOnFixture(t, "unused"), tea.WindowSizeMsg{Width: 100, Height: 12})
	buf, _ = press(addHits(t, buf, 0, 1), "B")
	_, find := search(t, onFixture(t, 100, 12), "deploy")
	return map[string]model{"search": find, "glossary": layoutModel(t), "buffer": buf}
}

// v wraps forward through split, detail and wide, V backward, in every view that has a layout.
func TestLayoutCycleForwardAndBackwardWrap(t *testing.T) {
	for name, m := range layoutViews(t) {
		for i, want := range []layoutMode{layoutDetail, layoutWide, layoutSplit} {
			if m, _ = press(m, "v"); m.layout != want {
				t.Fatalf("%s: v #%d: layout %d, want %d", name, i+1, m.layout, want)
			}
		}
		for i, want := range []layoutMode{layoutWide, layoutDetail, layoutSplit} {
			if m, _ = press(m, "V"); m.layout != want {
				t.Fatalf("%s: V #%d: layout %d, want %d", name, i+1, m.layout, want)
			}
		}
	}
}

// A layout without a list moves the focus into the detail pane, a card field in the glossary; the
// preview scrolls start at the top, the list comes back into the focus ring only when it shows.
func TestLayoutChangeMovesFocusIntoShownRegion(t *testing.T) {
	for name, m := range layoutViews(t) {
		m.search.detailScroll, m.bufScroll, m.gloss.scroll = 3, 3, 3
		m, _ = press(m, "v")
		if m.focus != focusDetail {
			t.Errorf("%s: detail layout: focus %v, want the detail pane", name, m.focus)
		}
		if m.search.detailScroll != 0 || m.bufScroll != 0 || m.gloss.scroll != 0 {
			t.Errorf("%s: scrolls %d %d %d, want 0", name, m.search.detailScroll, m.bufScroll, m.gloss.scroll)
		}
		if name == "glossary" && !slices.Contains(m.detailFields(), m.gloss.field) {
			t.Errorf("glossary: field %q is not a card field of the node", m.gloss.field)
		}
		if slices.Contains(m.focusStops(), focusStop{focusList, 0}) {
			t.Errorf("%s: the hidden list is a focus stop", name)
		}
		if m, _ = press(m, "v"); m.focus != focusDetail { // wide: the list shows again, the focus stays
			t.Errorf("%s: wide layout: focus %v, want it to stay in the detail pane", name, m.focus)
		}
		if !slices.Contains(m.focusStops(), focusStop{focusList, 0}) {
			t.Errorf("%s: the shown list is no focus stop", name)
		}
	}
}

// The layout holds across views: a view opened under the detail layout has no list to focus.
func TestLayoutHoldsAcrossViews(t *testing.T) {
	m := layoutViews(t)["search"]
	m, _ = press(m, "v", "B")
	if m.screen != screenBuffer || m.layout != layoutDetail || m.focus != focusDetail {
		t.Fatalf("buffer: screen %v layout %d focus %v, want detail layout and focus", m.screen, m.layout, m.focus)
	}
	m, _ = press(m, "esc")
	if m.screen != screenSearch || m.layout != layoutDetail || m.focus != focusDetail {
		t.Errorf("back to search: screen %v layout %d focus %v, want detail layout and focus", m.screen, m.layout, m.focus)
	}
}

// With the focus in the preview the cursor keys scroll it a line at a time and leave the cursor.
func TestPreviewFocusScrollsOneLine(t *testing.T) {
	views := layoutViews(t)
	for _, name := range []string{"search", "buffer"} {
		m, _ := press(views[name], "tab")
		if m.focus != focusDetail {
			t.Fatalf("%s: tab: focus %v, want the preview", name, m.focus)
		}
		scroll := func() int { return max(m.search.detailScroll, m.bufScroll) }
		cursor := m.search.cursor + m.bufCursor
		m, _ = press(m, "j")
		if scroll() != 1 {
			t.Fatalf("%s: j: scroll %d, want 1", name, scroll())
		}
		m, _ = press(m, "down")
		if scroll() != 2 {
			t.Errorf("%s: down: scroll %d, want 2", name, scroll())
		}
		m, _ = press(m, "up", "k")
		if scroll() != 0 {
			t.Errorf("%s: up, k: scroll %d, want 0", name, scroll())
		}
		if m.search.cursor+m.bufCursor != cursor {
			t.Errorf("%s: the cursor moved", name)
		}
	}
}

// A glossary node without card fields (the root) is one focus stop, the Details pane itself; esc
// gives the focus back to the tree while it shows.
func TestGlossaryPaneIsAStopWithoutCardFields(t *testing.T) {
	m, _ := press(layoutModel(t), "g")
	if len(m.detailFields()) != 0 {
		t.Fatal("the root has card fields: the test proves nothing")
	}
	if !slices.Contains(m.focusStops(), focusStop{focusDetail, 0}) {
		t.Fatalf("stops %v lack the Details pane", m.focusStops())
	}
	if m, _ = press(m, "tab"); m.focus != focusDetail || m.gloss.field != "" {
		t.Fatalf("tab: focus %v field %q, want the pane", m.focus, m.gloss.field)
	}
	if m, _ = press(m, "esc"); m.focus != focusList || m.screen != screenGlossary {
		t.Errorf("esc: focus %v screen %v, want the tree", m.focus, m.screen)
	}
}
