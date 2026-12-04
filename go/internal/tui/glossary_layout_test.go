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
		want glossLayout
	}{{"v", glossCardsFull}, {"v", glossTreeWide}, {"v", glossTreeNarrow}, {"V", glossTreeWide}, {"V", glossCardsFull}} {
		m, _ = press(m, step.key)
		if m.gloss.layout != step.want || m.gloss.cursor != cursor {
			t.Fatalf("after %s: layout %d cursor %d, want layout %d cursor %d", step.key, m.gloss.layout, m.gloss.cursor, step.want, cursor)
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
	if lw, _ := m.gloss.layout.widths(118); lw != func() int { l, _ := splitWidths(118); return l }() {
		t.Errorf("narrow tree is %d cells, want the width of the search results", lw)
	}
	wide, _ := m.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	if dw, _ := wide.(model).glossaryDetailSize(); dw < cardStackW {
		t.Errorf("card pane in the narrow-tree layout at 200 columns is %d cells, want rows side by side", dw)
	}
}

// ctrl+d in each layout scrolls to the bottom of the last card: the bound follows the pane width.
func TestGlossaryLayoutScrollBound(t *testing.T) {
	m := layoutModel(t)
	for range glossLayoutCount {
		for range 30 {
			next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
			m = next.(model)
		}
		cw, ch := m.glossaryDetailSize()
		cards := m.glossaryCards(cw, ch)
		if want := max(len(cards)-ch, 0); m.gloss.scroll != want {
			t.Errorf("layout %d: scroll %d, want %d", m.gloss.layout, m.gloss.scroll, want)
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

// The command center's layout commands step the glossary ring in the glossary view and stay there.
func TestGlossaryLayoutCommands(t *testing.T) {
	m := layoutModel(t)
	run := func(name string) {
		i := slices.IndexFunc(paletteCommands(), func(c command) bool { return c.name == name })
		next, _ := paletteCommands()[i].run(m)
		m = next.(model)
	}
	run("previous: layout")
	if m.screen != screenGlossary || m.gloss.layout != glossTreeWide || m.layout != layoutSplit {
		t.Fatalf("previous: layout: screen %v, glossary layout %d, search layout %d", m.screen, m.gloss.layout, m.layout)
	}
	run("next: layout")
	if m.screen != screenGlossary || m.gloss.layout != glossTreeNarrow {
		t.Errorf("next: layout: screen %v, glossary layout %d", m.screen, m.gloss.layout)
	}
}
