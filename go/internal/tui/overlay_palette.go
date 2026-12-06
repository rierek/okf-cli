// Copied from lif internal/tui/overlay_palette.go at commit d0cd455 (paletteItem, palFiltered,
// openPalette, keyPalette, paletteBox), adapted: the entries come from the okf key map
// (paletteCommands) and name the same action as their key; ctrl+k opens it from every view, also
// inside the query field; an open overlay keeps the key.

package tui

import (
	"slices"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// paletteState is the state of overlayPalette: the filter text and the cursor over the rows left.
type paletteState struct {
	query string
	list  listState
}

// command is one row of the command center: `<verb>: <object>` (or a bare verb), the key that
// runs the same action, the action itself and the precondition that lists it (nil: always).
type command struct {
	name string
	key  keybind.Binding
	run  func(model) (tea.Model, tea.Cmd)
	when func(model) bool
}

func (m model) onHit() bool        { return m.screen == screenSearch && m.search.focused() != nil }
func (m model) inBuffer() bool     { return m.screen == screenBuffer }
func (m model) hasEntries() bool   { return m.inBuffer() && m.bufferFilled() }
func (m model) bufferFilled() bool { return len(m.buf.entries) > 0 }
func (m model) inGlossary() bool   { return m.screen == screenGlossary }
func notIn(s screenKind) func(model) bool {
	return func(m model) bool { return m.screen != s }
}

// paletteCommands lists every action of the key map and every view, sorted by name. A command
// that acts on a hit, a buffer entry or a glossary node is listed only where its key acts; the
// other keys of the map (cursor steps, focus ring, dialogs, text box, filter menus) have no
// command, see TestPaletteCoversKeyMap.
func paletteCommands() []command {
	k := keys
	press := func(b keybind.Binding) func(model) (tea.Model, tea.Cmd) {
		return func(m model) (tea.Model, tea.Cmd) { return m.press(b) }
	}
	// inGloss gives the field of the glossary view up the focus first, as the key finds it.
	inGloss := func(b keybind.Binding) func(model) (tea.Model, tea.Cmd) {
		return func(m model) (tea.Model, tea.Cmd) {
			next, _ := m.setFocus(focusList)
			return next.(model).press(b)
		}
	}
	view := func(name string, b keybind.Binding, s screenKind) command {
		return command{name, b, func(m model) (tea.Model, tea.Cmd) { return m.showView(s) }, notIn(s)}
	}
	cs := []command{
		{"add: note", k.Note, press(k.Note), func(m model) bool { return m.onHit() || m.hasEntries() }},
		{"add: task", k.Task, press(k.Task), model.onHit},
		{"toggle: hit", k.BufferToggle, press(k.BufferToggle), model.onHit},
		{"edit: hit", k.Edit, press(k.Edit), model.onHit},
		{"next: layout", k.LayoutNext, press(k.LayoutNext), nil},
		{"previous: layout", k.LayoutPrev, press(k.LayoutPrev), nil},
		{"run: search", k.Run, func(m model) (tea.Model, tea.Cmd) {
			m, _ = m.showView(screenSearch)
			return m.startSearch()
		}, nil},
		{"focus: query", k.Search, func(m model) (tea.Model, tea.Cmd) {
			m, _ = m.showView(screenSearch)
			return m.setFocus(focusQuery)
		}, nil},
		{"focus: filters", k.Filter, func(m model) (tea.Model, tea.Cmd) {
			m, _ = m.showView(screenSearch)
			return m.press(k.Filter)
		}, nil},
		{"clear: filters", k.FilterClear, func(m model) (tea.Model, tea.Cmd) {
			m, _ = m.showView(screenSearch)
			return m.clearFilters()
		}, nil},
		view("view: search", k.ViewSearch, screenSearch),
		view("view: buffer", k.ViewBuffer, screenBuffer),
		view("view: types", k.ViewTypes, screenTypes),
		view("view: tags", k.ViewTags, screenTags),
		view("view: glossary", k.ViewGlossary, screenGlossary),
		{"rename: entry", k.GlossaryRename, inGloss(k.GlossaryRename), model.inGlossary},
		{"remove: register entry", k.GlossaryRemove, inGloss(k.GlossaryRemove), model.inGlossary},
		{"open: entry in its project", k.GlossaryJump, inGloss(k.GlossaryJump), model.inGlossary},
		{"remove: entry", k.BufferDrop, press(k.BufferDrop), model.hasEntries},
		{"clear: buffer", k.BufferClear, press(k.BufferClear), model.hasEntries},
		{"copy: buffer", k.Copy, func(m model) (tea.Model, tea.Cmd) { return m.copyBuffer() }, model.bufferFilled},
		{"send: buffer", k.Send, func(m model) (tea.Model, tea.Cmd) { return m.send() }, model.bufferFilled},
		{"refresh: indexes", k.Refresh, func(m model) (tea.Model, tea.Cmd) { return m.startRefresh() }, nil},
		{"show: help", k.Help, func(m model) (tea.Model, tea.Cmd) { return m.openHelp(), nil }, nil},
		{"app: quit", k.Quit, func(m model) (tea.Model, tea.Cmd) { return m.askQuit() }, nil},
	}
	slices.SortStableFunc(cs, func(a, b command) int { return strings.Compare(a.name, b.name) })
	return cs
}

// keyOf is the key message of the first key of b. It covers the keys the commands press: single
// characters and space.
func keyOf(b keybind.Binding) tea.KeyMsg {
	switch k := b.Keys()[0]; k {
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
}

// press sends the key of b through handleKey, the way the user presses it: the body has the focus
// where a text input or the filter bar would take the key, and on the search screen, where the
// list keys act.
func (m model) press(b keybind.Binding) (tea.Model, tea.Cmd) {
	if m.screen == screenSearch || m.focus == focusQuery || m.focus == focusFilter {
		m = m.focusBody()
		m = m.blurInputs()
	}
	return m.handleKey(keyOf(b))
}

// palFiltered is the commands that match the filter text, in the order of paletteCommands.
func (m model) palFiltered() []command {
	return slices.DeleteFunc(paletteCommands(), func(c command) bool {
		return c.when != nil && !c.when(m) || !fuzzyMatch(m.palette.query, c.name)
	})
}

// openPalette opens the command center with an empty filter.
func (m model) openPalette() model {
	m.overlay = overlayPalette
	m.palette = paletteState{}
	m.palette.list.setLen(len(m.palFiltered()))
	return m
}

// keyPalette handles input while the command center is open (full capture).
func (m model) keyPalette(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keybind.Matches(msg, keys.Back), keybind.Matches(msg, keys.Palette):
		m.overlay = overlayNone
	case keybind.Matches(msg, keys.ArrowUp):
		m.palette.list.move(-1)
	case keybind.Matches(msg, keys.ArrowDown):
		m.palette.list.move(1)
	case keybind.Matches(msg, keys.ShowDetail):
		if items := m.palFiltered(); m.palette.list.cursor < len(items) {
			run := items[m.palette.list.cursor].run
			m.overlay, m.palette = overlayNone, paletteState{}
			return run(m)
		}
	case msg.Type == tea.KeyBackspace:
		if r := []rune(m.palette.query); len(r) > 0 {
			m.palette.query = string(r[:len(r)-1])
			m.palette.list.setLen(len(m.palFiltered()))
		}
	case msg.Type == tea.KeyRunes, msg.Type == tea.KeySpace:
		m.palette.query += string(msg.Runes)
		m.palette.list.setLen(len(m.palFiltered()))
	}
	return m, nil
}

// paletteBox renders the floating command center: the filter line, a rule and the rows, a window
// of them when the terminal is short. The key of a command stands dimmed at the right.
func (m model) paletteBox() string {
	items := m.palFiltered()
	w := m.modalWidth(modalMedium)
	var b strings.Builder
	b.WriteString(theme.Accent.Render("> ") + m.palette.query + "▏\n")
	b.WriteString(theme.Dim.Render(strings.Repeat("─", w-4)) + "\n")
	if len(items) == 0 {
		b.WriteString(theme.Label.Render("(no matches)") + "\n")
	}
	_, h := m.size()
	visible := max(h-8, 3) // the box adds border, title, filter line, rule and footer
	cursor := m.palette.list.cursor
	start := windowStart(len(items), visible, cursor)
	window := items[start:min(start+visible, len(items))]
	room := w - 6 // border, padding and the cursor mark
	b.WriteString(menuList(len(window), cursor-start, func(i int, sel bool) string {
		name, hint := window[i].name, window[i].key.Help().Key
		pad := strings.Repeat(" ", max(room-lipgloss.Width(name)-lipgloss.Width(hint), 1))
		if sel {
			name = theme.Header.Render(name)
		}
		return name + pad + theme.Label.Render(hint)
	}))
	footer := theme.Label.Render("type to filter") + hintSep + renderBindings([]keybind.Binding{relabel(keys.ArrowUp, "up"), relabel(keys.ArrowDown, "down"), relabel(keys.ShowDetail, "run"), relabel(keys.Back, "close")})
	return modalPanel("Command center", b.String(), footer, w, theme.BorderFocus)
}
