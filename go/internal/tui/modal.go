// Copied from lif internal/tui/modal.go at commit 2056715, adapted: clampModalWidth comes from lif
// internal/tui/box_filter_facets.go. menuList is copied from the same modal.go at commit d0cd455
// for the command center.

package tui

import (
	"fmt"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// rebaseBg re-opens the Base background colour after every inner ESC[0m reset. Without it, inner
// resets (theme.Header.Render, ...) let cells fall back to the terminal background. Profile aware;
// under the Ascii profile the colour carries no escape, so nothing leaks.
func rebaseBg(s string) string {
	c := lipgloss.ColorProfile().Color(string(theme.Base))
	if c == nil {
		return s
	}
	open := termenv.CSI + c.Sequence(true) + "m"
	return strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+open)
}

// modalBox frames pre-rendered content as a floating overlay modal.
// border is theme.BorderFocus (default) or theme.Danger (destructive dialogs).
func modalBox(inner string, width int, border lipgloss.Color) string {
	return lipgloss.NewStyle().
		Width(width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		BorderBackground(theme.Base).
		Background(theme.Base).
		Padding(0, 1).
		Render(rebaseBg(inner))
}

// modalPanel builds a standard modal: header title, body and an optional footer, inside
// modalBox. The body brings its own inner line breaks; the footer is pre-rendered (renderBindings)
// and wrapped here between hints: modalBox's own wrap does not see the spaces behind a colour
// escape and would cut the footer at the box width.
func modalPanel(title, body, footer string, width int, border lipgloss.Color) string {
	var b strings.Builder
	b.WriteString(theme.Header.Render(title) + "\n")
	b.WriteString(body)
	if footer != "" {
		b.WriteString("\n" + wrapText(footer, width-2))
	}
	return modalBox(b.String(), width, border)
}

// clampModalWidth clamps the preferred width of a floating box to the terminal width: it shrinks
// on narrow terminals (termW-4 leaves two columns of margin on each side), floor 24.
func clampModalWidth(pref, termW int) int {
	w := pref
	if termW > 4 && termW-4 < w {
		w = termW - 4
	}
	if w < 24 {
		w = 24
	}
	return w
}

// modalSize is one of the three box widths: every floating box is small, medium or large, so that
// the boxes of one kind have one width and moving between them does not make the box jump.
type modalSize int

const (
	modalSmall  modalSize = 48 // confirm dialogs and the value menu
	modalMedium modalSize = 72 // command center, help, root menu, filter menu
	modalLarge  modalSize = 88 // text box, field confirm, glossary dialogs, agents
)

// modalWidth is the width of a box of size s on this terminal.
func (m model) modalWidth(s modalSize) int { return clampModalWidth(int(s), m.width) }

// modalWidthFor is the width of a box that holds need cells of content plus its padding, at most
// the width of size limit.
func (m model) modalWidthFor(need int, limit modalSize) int {
	return clampModalWidth(min(need+2, int(limit)), m.width)
}

// bodyRows is the number of text rows a stable box shows of n lines: all of them, or one less than
// the body when they do not fit, which leaves the row for the scroll line.
func (m model) bodyRows(n int) int {
	if n > m.stableRows() {
		return m.stableRows() - 1
	}
	return m.stableRows()
}

// scrollBody is the window of lines at scroll, in the rows bodyRows leaves; a body that does not
// fit ends in the line `↑/↓ rows a-b of n`.
func (m model) scrollBody(lines []string, scroll int) string {
	rows := m.bodyRows(len(lines))
	start := min(scroll, max(len(lines)-rows, 0))
	shown := lines[start:min(start+rows, len(lines))]
	body := strings.Join(shown, "\n")
	if len(lines) > m.stableRows() {
		body += "\n" + theme.Muted.Render(fmt.Sprintf("↑/↓ rows %d-%d of %d", start+1, start+len(shown), len(lines)))
	}
	return body
}

// scrolled is the scroll position after the key msg moves a window over n lines (↑/↓ one row,
// pgup/pgdn a page, as scrollBody shows it); ok is false for any other key.
func (m model) scrolled(msg tea.KeyMsg, scroll, n int) (next int, ok bool) {
	rows := m.bodyRows(n)
	var delta int
	switch {
	case keybind.Matches(msg, keys.Up):
		delta = -1
	case keybind.Matches(msg, keys.Down):
		delta = 1
	case keybind.Matches(msg, keys.PageUp):
		delta = -rows
	case keybind.Matches(msg, keys.PageDown):
		delta = rows
	default:
		return scroll, false
	}
	return min(max(scroll+delta, 0), max(n-rows, 0)), true
}

// stableRows is the number of body rows of those boxes: 10, fewer on a short terminal (the border,
// the title and the footer take four rows, the screen around the box four more).
func (m model) stableRows() int {
	if m.height <= 0 {
		return 10
	}
	return min(10, max(m.height-8, 3))
}

// stableBox frames body in the large box of stableRows: a body of fewer lines is padded
// to stableRows (callers keep it to at most that many), and the title, the body lines and the
// footer are cut to the width of the box, so that nothing wraps and the box keeps its size.
func (m model) stableBox(title, body, footer string, border lipgloss.Color) string {
	w := m.modalWidth(modalLarge) - 2 // the padding of modalBox
	lines := strings.Split(body, "\n")
	for len(lines) < m.stableRows() {
		lines = append(lines, "")
	}
	lines = append([]string{theme.Header.Render(truncate(title, w))}, lines...)
	for i, l := range lines {
		lines[i] = truncate(l, w)
	}
	lines = append(lines, truncate(footer, w))
	return modalBox(strings.Join(lines, "\n"), m.modalWidth(modalLarge), border)
}

// menuList renders a selection list with a ▸ cursor (Accent) before the active entry. render(i,
// selected) returns the entry text after the cursor. Every line ends with "\n".
func menuList(n, cursor int, render func(i int, selected bool) string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		sel := i == cursor
		c := "  "
		if sel {
			c = theme.Accent.Render("▸ ")
		}
		b.WriteString(c + render(i, sel) + "\n")
	}
	return b.String()
}
