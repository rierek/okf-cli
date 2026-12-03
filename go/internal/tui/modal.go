// Copied from lif internal/tui/modal.go at commit 2056715, adapted: clampModalWidth comes from lif
// internal/tui/box_filter_facets.go. menuList is copied from the same modal.go at commit d0cd455
// for the command center.

package tui

import (
	"strings"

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
// border is theme.Mauve (default) or theme.Red (destructive dialogs).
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

// modalPanel builds a standard modal: header title, body and an optional dim footer, inside
// modalBox. The body brings its own inner line breaks.
func modalPanel(title, body, footer string, width int, border lipgloss.Color) string {
	var b strings.Builder
	b.WriteString(theme.Header.Render(title) + "\n")
	b.WriteString(body)
	if footer != "" {
		b.WriteString("\n" + theme.Dim.Render(footer))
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

// stableWidth is the width of the glossary form, the text box and the glossary dialogs: one box
// size, so that moving between them does not make the box jump.
func (m model) stableWidth() int { return clampModalWidth(88, m.width) }

// stableRows is the number of body rows of those boxes: 10, fewer on a short terminal (the border,
// the title and the footer take four rows, the screen around the box four more).
func (m model) stableRows() int {
	if m.height <= 0 {
		return 10
	}
	return min(10, max(m.height-8, 3))
}

// stableBox frames body in the box of stableWidth and stableRows, whatever the content: the body is
// cut or padded to exactly stableRows lines, and the title, the body lines and the footer are cut
// to the width of the box, so that nothing wraps and the box never changes its size.
func (m model) stableBox(title, body, footer string, border lipgloss.Color) string {
	w := m.stableWidth() - 2 // the padding of modalBox
	lines := strings.Split(body, "\n")
	for len(lines) < m.stableRows() {
		lines = append(lines, "")
	}
	lines = append([]string{theme.Header.Render(truncate(title, w))}, lines[:m.stableRows()]...)
	for i, l := range lines {
		lines[i] = truncate(l, w)
	}
	lines = append(lines, truncate(footer, w))
	return modalBox(strings.Join(lines, "\n"), m.stableWidth(), border)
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
