package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// fitSizes are the terminal sizes the frame must fill exactly: the smallest conforming one and
// the golden size (GEN-1).
var fitSizes = [][2]int{{80, 24}, {100, 30}}

// fitViews builds each of the five views at w×h with content in every pane.
var fitViews = []struct {
	screen screenKind
	build  func(t *testing.T, w, h int) model
}{
	{screenSearch, func(t *testing.T, w, h int) model { return fitSearch(t, w, h) }},
	{screenBuffer, func(t *testing.T, w, h int) model {
		m, _ := fitSearch(t, w, h).showView(screenBuffer)
		return m
	}},
	{screenTags, func(t *testing.T, w, h int) model {
		m, _ := onFixture(t, w, h).showView(screenTags)
		return m
	}},
	{screenTypes, func(t *testing.T, w, h int) model {
		m, _ := onFixture(t, w, h).showView(screenTypes)
		return m
	}},
	{screenGlossary, func(t *testing.T, w, h int) model { return fitGlossary(t, glossaryFixture(t, cardsRegister), w, h) }},
}

// fitSearch is the search view with hits, the first two in the buffer, the second with a note.
func fitSearch(t *testing.T, w, h int) model {
	t.Helper()
	_, m := search(t, onFixture(t, w, h), "deploy")
	m = addHits(t, m, 0, 1)
	return saveNote(m.moveCursor(1), "check the rollback\nstep first")
}

// fitGlossary is the glossary view of root at w×h with the cursor on a term of the cards fixture.
func fitGlossary(t *testing.T, root string, w, h int) model {
	t.Helper()
	next, _ := glossaryOn(t, root).Update(tea.WindowSizeMsg{Width: w, Height: h})
	return walkTo(t, next.(model), "Basics", "Alpha")
}

// withAgents opens the agent picker over m with one agent that takes text and one that is blocked.
func withAgents(m model) model {
	m.overlay = overlayAgents
	m.agents = agentPicker{agents: []herdrAgent{
		{Agent: "claude", Status: "idle", Pane: "w1:p2", Workspace: "w1", Cwd: "/srv/some/deep/project/directory", Title: "refactor the tui"},
		{Agent: "codex", Status: "blocked", Pane: "w2:p1", Workspace: "w2", Cwd: "/srv/other", Title: "waiting for approval"},
	}}
	return m
}

const longToast = "A toast title that is much longer than the box the terminal leaves for it, on purpose"

// fitOverlays opens one overlay (or a toast) over a view; only names the view it needs, if any.
var fitOverlays = []struct {
	name string
	only screenKind // valid when screen is set
	set  bool
	open func(t *testing.T, m model) model
}{
	{"none", 0, false, func(t *testing.T, m model) model { return m }},
	{"help", 0, false, func(t *testing.T, m model) model { return m.openHelp() }},
	{"palette", 0, false, func(t *testing.T, m model) model { return m.openPalette() }},
	{"root menu", 0, false, func(t *testing.T, m model) model {
		m, _ = m.openRootMenu()
		for i := range 40 { // more roots than rows: the menu windows them
			m.rootMenu.roots = append(m.rootMenu.roots, fmt.Sprintf("/srv/other/catalogue-%02d", i))
		}
		return m
	}},
	{"filter menu", screenSearch, true, func(t *testing.T, m model) model {
		m.filters.field = fieldTag
		m, _ = m.openFilterField()
		if m.overlay != overlayFilterMenu {
			t.Fatalf("overlay %v, want the tag menu", m.overlay)
		}
		return m
	}},
	{"quit confirm", 0, false, func(t *testing.T, m model) model {
		next, _ := m.askQuit()
		return next.(model)
	}},
	{"clear confirm", screenBuffer, true, func(t *testing.T, m model) model { return m.openConfirm(clearBufferDialog(2)) }},
	{"text box", 0, false, func(t *testing.T, m model) model {
		m, _ = m.openText("fit", "Note", strings.Repeat("a long line of note text ", 8), func(m model, _ string) (model, tea.Cmd) { return m, nil })
		return m
	}},
	{"agents", 0, false, func(t *testing.T, m model) model {
		return withAgents(m)
	}},
	{"value menu", 0, false, func(t *testing.T, m model) model {
		return m.openValueMenu("Status", []string{"draft", "approved", "deprecated"}, "draft", "save",
			func(m model, _ string) (tea.Model, tea.Cmd) { return m, nil })
	}},
	{"glossary rename", screenGlossary, true, func(t *testing.T, m model) model {
		next, _ := m.openRenameDialog()
		return next.(model)
	}},
	{"glossary remove", screenGlossary, true, func(t *testing.T, m model) model {
		next, _ := m.openRemoveDialog()
		return next.(model)
	}},
	{"toast info", 0, false, func(t *testing.T, m model) model {
		m, _ = m.showToast(toastInfo, "Copied", "3 entries", false)
		return m
	}},
	{"toast warn", 0, false, func(t *testing.T, m model) model { m, _ = m.showToast(toastWarn, longToast, longToast, true); return m }},
	{"toast error", 0, false, func(t *testing.T, m model) model {
		m, _ = m.showToast(toastError, longToast, longToast+longToast, true)
		return m
	}},
}

// Every view in every layout, bare and under every overlay or toast, fills the terminal exactly at
// 80×24 and 100×30: no line wider, the height the terminal's (GEN-1, VIS-18).
func TestEveryViewFitsTheTerminal(t *testing.T) {
	for _, size := range fitSizes {
		for _, v := range fitViews {
			base := v.build(t, size[0], size[1])
			if base.screen != v.screen {
				t.Fatalf("built screen %v, want %v", base.screen, v.screen)
			}
			for l := layoutSplit; l < layoutCount; l++ {
				for _, o := range fitOverlays {
					if o.set && o.only != v.screen {
						continue
					}
					name := fmt.Sprintf("%dx%d/screen %d/layout %d/%s", size[0], size[1], v.screen, l, o.name)
					t.Run(name, func(t *testing.T) {
						m := o.open(t, base.setLayout(l))
						switch {
						case strings.HasPrefix(o.name, "toast"):
							if m.toast == nil {
								t.Fatal("no toast shown")
							}
						case o.name != "none" && m.overlay == overlayNone:
							t.Fatalf("%s did not open", o.name)
						}
						assertFits(t, m)
					})
				}
			}
		}
	}
}

// A card save that breaks another register opens the confirmation, which fits in every layout too.
func TestFieldConfirmFitsTheTerminal(t *testing.T) {
	for _, size := range fitSizes {
		next, _ := termOn(t, editRoot(t), "Gamma").Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m := pressWrite(next.(model), "s", "down", "enter")
		if m.overlay != overlayFieldConfirm {
			t.Fatalf("overlay %v, want the field confirmation", m.overlay)
		}
		for l := layoutSplit; l < layoutCount; l++ {
			assertFits(t, m.setLayout(l))
		}
	}
}
