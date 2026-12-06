// Key capture order from lif internal/tui/update.go (handleKey) at commit 2056715, adapted. Written,
// not copied: the okf model has no views, forms or palette yet.

package tui

import (
	"slices"
	"strings"
	"time"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// Init starts the blink of the focused query field.
func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.checkIndexes(), loadSnapshot(m.roots, m.snapSeq), rememberRootCmd(m.root))
}

// Update routes a message to its handler.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.overlay == overlayText { // the open text box follows the new size
			m.text.area.SetWidth(m.textWidth())
			m.text.area.SetHeight(m.textHeight())
		}
		return m, nil
	case toastExpiredMsg:
		return m.handleToastExpired(msg)
	case indexCheckedMsg:
		return m.handleIndexChecked(msg)
	case rootRememberedMsg:
		return m.handleRootRemembered(msg)
	case registerWrittenMsg:
		return m.handleRegisterWritten(msg)
	case indexRefreshedMsg:
		return m.handleIndexRefreshed(msg)
	case semanticPlanMsg:
		return m.handleSemanticPlan(msg)
	case searchDoneMsg:
		return m.handleSearchDone(msg)
	case snapshotMsg:
		return m.handleSnapshot(msg)
	case liveSearchMsg:
		return m.handleLiveSearch(msg)
	case fileEditedMsg:
		return m.handleFileEdited(msg)
	case textEditedMsg:
		return m.handleTextEdited(msg)
	case handoffPickMsg:
		return m.handleHandoffPick(msg)
	case handoffSentMsg:
		return m.handleHandoffSent(msg)
	case copiedMsg:
		return m.handleCopied(msg)
	case taskDoneMsg:
		return m.handleTaskDone(msg)
	case spinner.TickMsg:
		return m.handleSpinner(msg)
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	if m.overlay == overlayText { // cursor blink ticks of the text area
		var cmd tea.Cmd
		m.text.area, cmd = m.text.area.Update(msg)
		return m, cmd
	}
	if m.overlay == overlayGlossary && m.gdlg.stage == stageName { // cursor blink ticks of the name field
		var cmd tea.Cmd
		m.gdlg.input, cmd = m.gdlg.input.Update(msg)
		return m, cmd
	}
	if m.focus == focusQuery { // cursor blink ticks
		var cmd tea.Cmd
		switch {
		case m.screen == screenGlossary:
			m.gloss.input, cmd = m.gloss.input.Update(msg)
		case m.isFacet():
			v := m.facet()
			v.input, cmd = v.input.Update(msg)
			m = m.withFacet(v)
		default:
			m.query, cmd = m.query.Update(msg)
		}
		return m, cmd
	}
	return m, nil
}

// handleKey is the key capture order; the first stage that owns the key consumes it:
//
//  1. ctrl+c quits at once, from every state.
//  2. The open overlay (dialogs, help, menus, palette, text box) captures every key, esc among them.
//  3. ctrl+k opens the command center, also inside a text input.
//  4. esc takes the step of the esc ladder (escStep): inside out, it empties the query field,
//     leaves the filter bar or the detail pane, drops the query and the filters, leaves the view;
//     where none is left, it dismisses a sticky toast.
//  5. A focused text input takes the text keys; tab and shift+tab step the focus ring before it.
//  6. The global keys outside a text input: A send, ? help, q quit dialog, y copy the buffer,
//     r choose the index to refresh, f and X filters, tab and shift+tab focus ring, / query field.
//  7. v and V step the layout, S L T Y B switch the view; both are inert in a text input and in
//     the filter bar.
//  8. The keys of the view.
func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if keybind.Matches(msg, keys.QuitNow) {
		return m, tea.Quit
	}
	switch m.overlay {
	case overlayConfirm:
		return m.keyConfirm(msg)
	case overlayHelp:
		return m.keyHelp(msg)
	case overlayText:
		return m.keyText(msg)
	case overlayFilterMenu:
		return m.keyFilterMenu(msg)
	case overlayRefresh:
		return m.keyRefresh(msg)
	case overlayRoot:
		return m.keyRoot(msg)
	case overlayAgents:
		return m.keyAgents(msg)
	case overlayPalette:
		return m.keyPalette(msg)
	case overlayValueMenu:
		return m.keyValueMenu(msg)
	case overlayFieldConfirm:
		return m.keyFieldConfirm(msg)
	case overlayGlossary:
		return m.keyGlossaryDialog(msg)
	}
	if keybind.Matches(msg, keys.Palette) {
		return m.openPalette(), nil
	}
	if keybind.Matches(msg, keys.Back) {
		return m.escBack()
	}
	if m.focus == focusQuery {
		return m.keyQuery(msg)
	}
	switch {
	case keybind.Matches(msg, keys.Send):
		return m.send()
	case keybind.Matches(msg, keys.Help):
		return m.openHelp(), nil
	case keybind.Matches(msg, keys.Quit):
		return m.askQuit()
	case keybind.Matches(msg, keys.Copy):
		return m.copyBuffer()
	case keybind.Matches(msg, keys.Refresh):
		return m.openRefresh()
	case keybind.Matches(msg, keys.Filter) && m.screen == screenSearch:
		m.filters.field = fieldRoot
		return m.setFocus(focusFilter)
	case keybind.Matches(msg, keys.Filter) && m.screen == screenGlossary:
		m.gloss.ffield = glossShowField
		return m.setFocus(focusFilter)
	case keybind.Matches(msg, keys.FilterClear) && m.screen == screenSearch:
		return m.clearFilters()
	case keybind.Matches(msg, keys.FilterClear) && m.screen == screenGlossary:
		m.gloss.f.show, m.gloss.f.allRegisters = showAll, false
		return m.rebuildGlossary(), nil
	case keybind.Matches(msg, keys.FocusIn):
		return m.stepFocus(1)
	case keybind.Matches(msg, keys.FocusOut):
		return m.stepFocus(-1)
	case keybind.Matches(msg, keys.Search) && m.screen != screenBuffer:
		return m.setFocus(focusQuery)
	}
	if next, ok := m.keyLayout(msg); ok {
		return next, nil
	}
	if next, cmd, ok := m.keyView(msg); ok {
		return next, cmd
	}
	if m.screen == screenBuffer {
		return m.keyBuffer(msg)
	}
	if m.isFacet() {
		return m.keyCatalogue(msg)
	}
	if m.screen == screenGlossary {
		switch m.focus {
		case focusFilter:
			return m.keyGlossaryFilter(msg)
		case focusDetail:
			if next, cmd, ok := m.keyGlossaryDetail(msg); ok {
				return next, cmd
			}
			// a key of the tree may move the cursor to a node without the focused field
			next, cmd := m.keyGlossary(msg)
			if nm, ok := next.(model); ok {
				next = nm.fixDetailFocus()
			}
			return next, cmd
		}
		return m.keyGlossary(msg)
	}
	if m.focus == focusFilter {
		return m.keyFilterBar(msg)
	}
	if m.focus == focusList || m.focus == focusDetail {
		if keybind.Matches(msg, keys.Edit) && m.search.focused() != nil {
			return m, m.openInEditor(m.search.focused().Abs)
		}
		if keybind.Matches(msg, keys.Task) && m.search.focused() != nil {
			return m.openTask(entryOf(*m.search.focused()))
		}
		if next, cmd, ok := m.keyBufferHit(msg); ok {
			return next, cmd
		}
		if m.focus == focusDetail {
			return m.keyPreview(msg), nil
		}
		next, _ := m.keyList(msg)
		return next, nil
	}
	return m, nil
}

// keyQuery handles a key while the query field has the focus: enter runs the full search, tab and
// shift+tab step the focus ring; every other key goes to the field, and a changed text starts a
// lexical search once typing paused for liveSearchDelay.
func (m model) keyQuery(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.screen == screenGlossary {
		return m.keyGlossaryQuery(msg)
	}
	if m.isFacet() {
		return m.keyFacetQuery(msg)
	}
	switch {
	case keybind.Matches(msg, keys.FocusIn):
		return m.stepFocus(1)
	case keybind.Matches(msg, keys.FocusOut):
		return m.stepFocus(-1)
	case keybind.Matches(msg, keys.Run):
		return m.startSearch()
	}
	before := m.query.Value()
	var cmd tea.Cmd
	m.query, cmd = m.query.Update(msg)
	if m.query.Value() == before {
		return m, cmd
	}
	m.search.typed++
	typed, query := m.search.typed, strings.TrimSpace(m.query.Value())
	tick := tea.Tick(liveSearchDelay, func(time.Time) tea.Msg { return liveSearchMsg{typed, query} })
	return m, tea.Batch(cmd, tick)
}

// setFocus moves the focus to target and focuses or blurs the query field with it.
func (m model) setFocus(target focusTarget) (tea.Model, tea.Cmd) {
	m.focus = target
	if target == focusList { // the list gives way to the detail pane while the layout hides it
		m = m.focusBody()
	}
	m = m.blurInputs()
	if target != focusQuery {
		return m, nil
	}
	switch m.screen {
	case screenGlossary:
		return m, m.gloss.input.Focus()
	case screenTags:
		return m, m.tags.input.Focus()
	case screenTypes:
		return m, m.types.input.Focus()
	}
	return m, m.query.Focus()
}

// focusStop is one stop of the focus ring: a target and, for the filter bar and the Preview pane,
// the field inside it.
type focusStop struct {
	target focusTarget
	index  int
}

// focusStops is the tab order of the screen. Search: the query field, each filter field, the list
// unless the layout hides it, the preview. Glossary: the query field, Show, Registers while Show
// is All (the only choice it acts on), the tree unless the layout hides it, then each card field
// of the node under the cursor (KEY-24), or the Preview pane itself when the node has none.
// Buffer: the list unless the layout hides it, the preview. Tags and types: the filter field, the
// list unless the layout hides it, the preview.
func (m model) focusStops() []focusStop {
	var stops []focusStop
	switch m.screen {
	case screenBuffer:
	case screenTags, screenTypes:
		stops = append(stops, focusStop{focusQuery, 0})
	case screenGlossary:
		stops = append(stops, focusStop{focusQuery, 0}, focusStop{focusFilter, glossShowField})
		if m.gloss.f.show == showAll {
			stops = append(stops, focusStop{focusFilter, glossRegistersField})
		}
	default:
		stops = append(stops, focusStop{focusQuery, 0})
		for i := range int(filterFieldCount) {
			stops = append(stops, focusStop{focusFilter, i})
		}
	}
	if m.layout.hasList() {
		stops = append(stops, focusStop{focusList, 0})
	}
	if m.screen != screenGlossary {
		return append(stops, focusStop{focusDetail, 0})
	}
	for i := range max(len(m.detailFields()), 1) {
		stops = append(stops, focusStop{focusDetail, i})
	}
	return stops
}

// focusIndex is the position of the focus in focusStops, 0 for a focus the ring does not hold.
func (m model) focusIndex() int {
	cur := focusStop{m.focus, 0}
	switch {
	case m.focus == focusFilter && m.screen == screenGlossary:
		cur.index = m.gloss.ffield
	case m.focus == focusFilter:
		cur.index = int(m.filters.field)
	case m.focus == focusDetail && m.screen == screenGlossary:
		cur.index = max(slices.Index(m.detailFields(), m.gloss.field), 0)
	}
	return max(slices.Index(m.focusStops(), cur), 0)
}

// stepFocus moves the focus delta stops along the focus ring, wrapping at both ends; a card field
// that gets the focus scrolls into view.
func (m model) stepFocus(delta int) (tea.Model, tea.Cmd) {
	stops := m.focusStops()
	n := len(stops)
	s := stops[((m.focusIndex()+delta)%n+n)%n]
	switch {
	case s.target == focusFilter && m.screen == screenGlossary:
		m.gloss.ffield = s.index
	case s.target == focusFilter:
		m.filters.field = filterField(s.index)
	case s.target == focusDetail && m.screen == screenGlossary:
		m.gloss.field = ""
		if fields := m.detailFields(); len(fields) > 0 {
			m.gloss.field = fields[s.index]
		}
		m = m.revealField()
	}
	return m.setFocus(s.target)
}
