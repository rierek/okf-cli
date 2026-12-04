package tui

import (
	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// layoutMode is how the body of a view shares its width between the list and the detail pane. One
// mode holds for every view; `v` and `V` step through the ring (VIS-17).
type layoutMode int

const (
	layoutSplit  layoutMode = iota // start: list as wide as splitWidths, detail the rest
	layoutDetail                   // detail at full width, no list
	layoutWide                     // list about 65 percent, detail narrow
	layoutCount
)

// hasList reports whether the mode shows the list pane.
func (l layoutMode) hasList() bool { return l != layoutDetail }

// widths splits innerW cells into the outer widths of the list pane (0: not shown) and the detail
// pane.
func (l layoutMode) widths(innerW int) (listW, detailW int) {
	switch l {
	case layoutDetail:
		return 0, innerW
	case layoutWide:
		listW = min(max(innerW*65/100, 16), max(innerW-24, 1))
		return listW, innerW - listW
	}
	return splitWidths(innerW)
}

// hasLayout reports whether the screen follows the layout ring: the types and tags views keep
// their one pane until they get a preview.
func (m model) hasLayout() bool { return m.screen != screenTypes && m.screen != screenTags }

// listShown reports whether the list pane of the screen is on screen.
func (m model) listShown() bool { return !m.hasLayout() || m.layout.hasList() }

// focusBody puts the focus on the list, or on the detail pane while the layout hides the list. In
// the glossary the detail focus lands on the first card field of the node, or on the pane itself
// when the node has none.
func (m model) focusBody() model {
	m.focus = focusList
	if m.listShown() {
		return m
	}
	m.focus = focusDetail
	if m.screen == screenGlossary {
		m.gloss.field = ""
		if fields := m.detailFields(); len(fields) > 0 {
			m.gloss.field = fields[0]
		}
	}
	return m
}

// setLayout shows layout l: a focus on the list moves into the detail pane when l hides the list,
// and the preview scrolls start at the top.
func (m model) setLayout(l layoutMode) model {
	m.layout = l
	m.gloss.scroll, m.search.detailScroll, m.bufScroll = 0, 0, 0
	if m.focus == focusList {
		m = m.focusBody()
	}
	return m
}

// keyLayout steps the layout ring on `v` and `V`, wrapping at both ends. The keys are text in a
// text input and inert in the filter bar. ok is false for any other key.
func (m model) keyLayout(msg tea.KeyMsg) (next model, ok bool) {
	if !m.hasLayout() || m.focus == focusQuery || m.focus == focusFilter {
		return m, false
	}
	switch {
	case keybind.Matches(msg, keys.LayoutNext):
		return m.setLayout((m.layout + 1) % layoutCount), true
	case keybind.Matches(msg, keys.LayoutPrev):
		return m.setLayout((m.layout + layoutCount - 1) % layoutCount), true
	}
	return m, false
}
