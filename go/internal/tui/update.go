// Key capture order from lif internal/tui/update.go (handleKey) at commit 2056715, adapted. Written,
// not copied: the okf model has no views, forms or palette yet.

package tui

import (
	"slices"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// Init starts the blink of the focused query field.
func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.checkIndexes(), rememberStartRoot(m.root))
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
	case indexRefreshedMsg:
		return m.handleIndexRefreshed(msg)
	case semanticPlanMsg:
		return m.handleSemanticPlan(msg)
	case searchDoneMsg:
		return m.handleSearchDone(msg)
	case fileEditedMsg:
		return m.handleFileEdited(msg)
	case textEditedMsg:
		return m.handleTextEdited(msg)
	case handoffPickMsg:
		return m.handleHandoffPick(msg)
	case formTickMsg:
		return m.handleFormTick(msg)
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
	if m.overlay == overlayTermForm { // cursor blink ticks of the focused field
		rows := slices.Clone(m.termForm.rows)
		var cmd tea.Cmd
		rows[m.termForm.cursor].in, cmd = rows[m.termForm.cursor].in.Update(msg)
		m.termForm.rows = rows
		return m, cmd
	}
	if m.overlay == overlayGlossary && m.gdlg.stage == stageName { // cursor blink ticks of the name field
		var cmd tea.Cmd
		m.gdlg.input, cmd = m.gdlg.input.Update(msg)
		return m, cmd
	}
	if m.focus == focusQuery { // cursor blink ticks
		var cmd tea.Cmd
		if m.screen == screenGlossary {
			m.gloss.input, cmd = m.gloss.input.Update(msg)
		} else {
			m.query, cmd = m.query.Update(msg)
		}
		return m, cmd
	}
	return m, nil
}

// handleKey is the key capture order; the first stage that owns the key consumes it:
//
//  1. ctrl+c quits at once, from every state.
//  2. The open overlay (confirm dialog, help, refresh dialog, text box) captures every key.
//  3. ctrl+k opens the command center, also inside a text input.
//  4. A focused text input takes the text keys; only the keys that must work inside a text field
//     (esc, tab, shift+tab) are handled before it.
//  5. The global keys: ? help, q quit dialog, tab and shift+tab focus ring, / query field, esc
//     dismisses a sticky toast.
//
// A later task adds its stages at the matching place: modal editors and forms next to the
// overlays, screen keys after the global keys.
func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if keybind.Matches(msg, keys.QuitNow) {
		return m, tea.Quit
	}
	switch m.overlay {
	case overlayConfirm:
		return m.keyConfirm(msg)
	case overlayHelp:
		return m.keyHelp(msg)
	case overlayRefresh:
		return m.keyRefresh(msg)
	case overlayText:
		return m.keyText(msg)
	case overlayFilterMenu:
		return m.keyFilterMenu(msg)
	case overlayRoot:
		return m.keyRoot(msg)
	case overlayAgents:
		return m.keyAgents(msg)
	case overlayPalette:
		return m.keyPalette(msg)
	case overlayTermForm:
		return m.keyTermForm(msg)
	case overlayGlossary:
		return m.keyGlossaryDialog(msg)
	}
	if keybind.Matches(msg, keys.Palette) {
		return m.openPalette(), nil
	}
	if keybind.Matches(msg, keys.Send) {
		return m.send()
	}
	if m.focus == focusQuery {
		return m.keyQuery(msg)
	}
	switch {
	case keybind.Matches(msg, keys.Help):
		return m.openHelp(), nil
	case keybind.Matches(msg, keys.Quit):
		return m.openConfirm(quitDialog), nil
	case keybind.Matches(msg, keys.Copy):
		return m.copyBuffer()
	case keybind.Matches(msg, keys.Refresh):
		m.overlay = overlayRefresh
		m.refreshKeyVar = missingKeyVar() // read once per opening, not per frame
		return m, nil
	case keybind.Matches(msg, keys.Filter) && m.screen == screenSearch:
		m.filters.field = fieldRoot
		return m.setFocus(focusFilter)
	case keybind.Matches(msg, keys.FilterClear) && m.screen == screenSearch:
		return m.clearFilters()
	case keybind.Matches(msg, keys.FocusIn) && m.screen == screenSearch:
		return m.stepFocus(1)
	case keybind.Matches(msg, keys.FocusOut) && m.screen == screenSearch:
		return m.stepFocus(-1)
	case keybind.Matches(msg, keys.Search) && (m.screen == screenSearch || m.screen == screenGlossary):
		return m.setFocus(focusQuery)
	case keybind.Matches(msg, keys.Back) && m.escDismissesToast():
		return m.dismissToast()
	}
	if m.screen == screenBuffer {
		return m.keyBuffer(msg)
	}
	if m.screen == screenTypes || m.screen == screenTags {
		return m.keyCatalogue(msg)
	}
	if m.screen == screenGlossary {
		return m.keyGlossary(msg)
	}
	if m.focus == focusFilter {
		return m.keyFilterBar(msg)
	}
	if m.focus == focusList {
		if keybind.Matches(msg, keys.Edit) && m.search.focused() != nil {
			return m, m.openInEditor(m.search.focused().Abs)
		}
		if keybind.Matches(msg, keys.Task) && m.search.focused() != nil {
			return m.openTask(entryOf(*m.search.focused()))
		}
		if next, cmd, ok := m.keyBufferHit(msg); ok {
			return next, cmd
		}
		next, _ := m.keyList(msg)
		return next, nil
	}
	return m, nil
}

// keyQuery handles a key while the query field has the focus: enter runs the search, esc leaves
// the field, tab and shift+tab step the focus ring; every other key goes to the field. Typing never starts a search.
func (m model) keyQuery(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.screen == screenGlossary {
		return m.keyGlossaryQuery(msg)
	}
	switch {
	case keybind.Matches(msg, keys.Back):
		return m.setFocus(focusList)
	case keybind.Matches(msg, keys.FocusIn):
		return m.stepFocus(1)
	case keybind.Matches(msg, keys.FocusOut):
		return m.stepFocus(-1)
	case keybind.Matches(msg, keys.Run):
		return m.startSearch()
	}
	var cmd tea.Cmd
	m.query, cmd = m.query.Update(msg)
	return m, cmd
}

// setFocus moves the focus to target and focuses or blurs the query field with it.
func (m model) setFocus(target focusTarget) (tea.Model, tea.Cmd) {
	m.focus = target
	m.query.Blur()
	m.gloss.input.Blur()
	if target != focusQuery {
		return m, nil
	}
	if m.screen == screenGlossary {
		return m, m.gloss.input.Focus()
	}
	return m, m.query.Focus()
}

// stepFocus moves the focus delta stops along the focus ring, wrapping at both ends. Inside the
// filter bar a step moves to the next field first and leaves the bar behind its last field; a
// step into the bar lands on its first (or last) field.
func (m model) stepFocus(delta int) (tea.Model, tea.Cmd) {
	if m.focus == focusFilter {
		if f := int(m.filters.field) + delta; f >= 0 && f < int(filterFieldCount) {
			m.filters.field = filterField(f)
			return m, nil
		}
	}
	i := 0
	for j, t := range focusRing {
		if t == m.focus {
			i = j
		}
	}
	n := len(focusRing)
	target := focusRing[((i+delta)%n+n)%n]
	if target == focusFilter {
		m.filters.field = fieldRoot
		if delta < 0 {
			m.filters.field = filterFieldCount - 1
		}
	}
	return m.setFocus(target)
}
