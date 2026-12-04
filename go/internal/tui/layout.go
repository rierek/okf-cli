package tui

import (
	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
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

// hasLayout reports whether the screen follows the layout ring and has a focus ring: the types
// and tags views keep their one pane until they get a preview.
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

// screenTitles are the names of the views in the header and in the toast of a view that cannot be
// read.
var screenTitles = map[screenKind]string{screenSearch: "Search", screenBuffer: "Buffer", screenTypes: "Types", screenTags: "Tags", screenGlossary: "Glossary"}

// showView switches to view s. The layout stays, the focus lands on the list (on the detail pane
// while the layout hides the list), no text input keeps the focus, and the data of the view is
// read in process. A view that cannot be read stays a toast and the screen stays.
func (m model) showView(s screenKind) (model, tea.Cmd) {
	var err error
	switch s {
	case screenGlossary:
		var set *glossary.Set
		if set, err = glossary.OpenAll(m.root); err == nil {
			return m.showGlossary(set), nil
		}
	case screenTags:
		m, err = m.loadTags()
	case screenTypes:
		m, err = m.loadTypes()
	case screenBuffer:
		m.bufCursor = min(m.bufCursor, max(len(m.buf.entries)-1, 0))
	}
	if err != nil {
		return m.showToast(toastError, screenTitles[s]+" not read", err.Error(), true)
	}
	m.screen = s
	m.query.Blur()
	m.gloss.input.Blur()
	m = m.focusBody()
	if s == screenBuffer {
		m = m.focusBuffer()
	}
	return m, nil
}

// keyView switches the view on S, L, T, Y and B. The keys are text in a text input and inert in
// the filter bar; on the view that shows already they do nothing. ok is false for any other key.
func (m model) keyView(msg tea.KeyMsg) (next model, cmd tea.Cmd, ok bool) {
	if m.focus == focusQuery || m.focus == focusFilter {
		return m, nil, false
	}
	for _, v := range []struct {
		key    keybind.Binding
		screen screenKind
	}{
		{keys.ViewSearch, screenSearch}, {keys.ViewGlossary, screenGlossary}, {keys.ViewTags, screenTags},
		{keys.ViewTypes, screenTypes}, {keys.ViewBuffer, screenBuffer},
	} {
		if keybind.Matches(msg, v.key) {
			if v.screen == m.screen {
				return m, nil, true
			}
			next, cmd = m.showView(v.screen)
			return next, cmd, true
		}
	}
	return m, nil, false
}

// escAction is the step esc takes now, from the inside of the screen to the outside.
type escAction int

const (
	escNone       escAction = iota // nothing is left to step out of
	escClearInput                  // empty the query field, leave it, show the result of the empty query
	escFocusList                   // leave the filter bar or the detail pane for the list
	escClear                       // drop the query and the filters
	escLeave                       // leave the view
)

// escStep is the step esc takes in the current state. The footer shows esc as Back only for a
// step; a sticky toast takes esc when none is left (KEY-28).
func (m model) escStep() escAction {
	switch {
	case m.focus == focusQuery:
		return escClearInput
	case m.focus == focusFilter, m.focus == focusDetail && m.listShown():
		return escFocusList
	case m.hasQueryOrFilter():
		return escClear
	case m.screen != screenSearch:
		return escLeave
	}
	return escNone
}

// hasQueryOrFilter reports whether the view holds a query or a filter that esc drops.
func (m model) hasQueryOrFilter() bool {
	switch m.screen {
	case screenSearch:
		return m.query.Value() != "" || m.search.asked != "" || m.filters.active()
	case screenGlossary:
		return m.gloss.input.Value() != "" || m.gloss.f != gFilter{}
	}
	return false
}

// escBack takes the step escStep names. Overlays take esc before, in handleKey.
func (m model) escBack() (tea.Model, tea.Cmd) {
	switch m.escStep() {
	case escClearInput:
		m, run := m.clearQuery()
		next, focus := m.setFocus(focusList)
		return next, tea.Batch(run, focus)
	case escFocusList:
		return m.setFocus(focusList)
	case escClear:
		return m.clearQueryAndFilters()
	case escLeave:
		if m.screen == screenGlossary {
			return m.jumpBack()
		}
		return m.showView(screenSearch)
	}
	if m.escDismissesToast() {
		return m.dismissToast()
	}
	return m, nil
}

// clearQuery empties the query of the screen and shows what the empty query leaves: the glossary
// tree unfiltered, the search the snapshot or, under filters, their concepts.
func (m model) clearQuery() (model, tea.Cmd) {
	if m.screen == screenGlossary {
		m.gloss.input.SetValue("")
		m.gloss.f.query = ""
		return m.rebuildGlossary(), nil
	}
	m.query.SetValue("")
	m.search.typed++ // a live search still pending is obsolete
	return m.runSearch("", false)
}

// clearQueryAndFilters drops the query and every filter of the screen, the root of the search
// excepted, and shows the result.
func (m model) clearQueryAndFilters() (tea.Model, tea.Cmd) {
	if m.screen == screenGlossary {
		m.gloss.input.SetValue("")
		m.gloss.f = gFilter{}
		return m.rebuildGlossary(), nil
	}
	m.filters.selected = [filterFieldCount][]string{}
	return m.clearQuery()
}
