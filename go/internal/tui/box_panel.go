// Copied from lif internal/tui/box_panel.go (panelBox, panelBoxWith), adapted: no hotkey badge and
// no focus frame yet (the keys of the glossary cards come with the card editing); panelBoxWith takes
// the finished top border, so a card can carry a badge there.

package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// cardFrame is the style of a card border. It is built per call: the theme can change at run time.
func cardFrame() lipgloss.Style { return lipgloss.NewStyle().Foreground(theme.Overlay) }

// panelBox frames pre-rendered multi-line content as a titled box of exactly width cells: the label
// in the top border, each content line framed by │ … │. content is wrapped to the inner width
// (width-4); a longer line is cut.
func panelBox(label, content string, width int) string {
	width = max(width, 8)
	return panelBoxWith(boxTopBorder(label, width, cardFrame()), content, width)
}

// panelBoxWith is panelBox under a given top border of width cells.
func panelBoxWith(top, content string, width int) string {
	width = max(width, 8)
	frame := cardFrame()
	inner := width - 4
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		l = clampVisible(l, inner)
		lines[i] = frame.Render("│") + " " + l + strings.Repeat(" ", max(inner-lipgloss.Width(l), 0)) + " " + frame.Render("│")
	}
	bot := frame.Render("╰" + borderDashes(width-2) + "╯")
	return top + "\n" + strings.Join(lines, "\n") + "\n" + bot
}
