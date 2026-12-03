// Copied from lif internal/tui/box_panel.go (panelBox, panelBoxWith), adapted: no focus frame;
// panelBoxWith takes the finished top and bottom borders, so a card can carry a badge or a hotkey
// there.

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
	return panelBoxWith(boxTopBorder(label, width, cardFrame()), "", content, width)
}

// panelBoxWith is panelBox between a given top border and bottom border of width cells; an empty
// bottom is the plain one.
func panelBoxWith(top, bot, content string, width int) string {
	width = max(width, 8)
	frame := cardFrame()
	inner := width - 4
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		l = clampVisible(l, inner)
		lines[i] = frame.Render("│") + " " + l + strings.Repeat(" ", max(inner-lipgloss.Width(l), 0)) + " " + frame.Render("│")
	}
	if bot == "" {
		bot = boxBottomBorder("", width, frame)
	}
	return top + "\n" + strings.Join(lines, "\n") + "\n" + bot
}
