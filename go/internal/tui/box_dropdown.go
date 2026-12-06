// Copied from lif internal/tui/box_dropdown.go (clampVisible, borderDashes, boxTopBorder,
// boxBottomBorder, boxTopBorderHotkey, dropdownBox) and internal/tui/box_detail_form.go
// (gridColWidths, gridRow) at commit 2056715, adapted: the dropdown box has no hotkey badge, a cell
// is a label and a value.

package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// boxGap is the blank column between two adjacent boxes of a row.
const boxGap = 1

func clampVisible(s string, n int) string {
	if n < 0 {
		n = 0
	}
	return ansi.Truncate(s, n, "")
}

func borderDashes(n int) string {
	if n < 1 {
		return ""
	}
	return strings.Repeat("─", n)
}

// boxTopBorder builds the ╭─ label ─…─╮ row at exactly width cells: the label in its own style,
// dashes and corners in frame.
func boxTopBorder(label string, width int, frame lipgloss.Style) string {
	labelStyle := lipgloss.NewStyle().Foreground(theme.Subtext)
	labelText := clampVisible(label, width-6)
	labelSeg := frame.Render("─ ") + labelStyle.Render(labelText) + frame.Render(" ")
	topFill := width - 2 - (2 + lipgloss.Width(labelText) + 1)
	return frame.Render("╭") + labelSeg + frame.Render(borderDashes(topFill)) + frame.Render("╮")
}

// hotkeyBadge is the " (x) " segment of a hotkey in a border; space-separated keys of one box give
// " (p) (o) ".
func hotkeyBadge(hotkey string) string {
	parts := strings.Fields(hotkey)
	for i, k := range parts {
		parts[i] = theme.BindingKey.Render("(" + k + ")")
	}
	return " " + strings.Join(parts, " ") + " "
}

// boxBottomBorder builds the ╰─…─ (x) ───╯ row at exactly width cells; an empty hotkey, or one the
// width cannot hold with its minimum dashes, gives the plain dash line.
func boxBottomBorder(hotkey string, width int, frame lipgloss.Style) string {
	plain := frame.Render("╰" + borderDashes(width-2) + "╯")
	if hotkey == "" {
		return plain
	}
	const minRightDashes, minLeftDashes = 3, 1
	badge := hotkeyBadge(hotkey)
	fill := width - 2 - lipgloss.Width(badge) - minRightDashes
	if fill < minLeftDashes {
		return plain
	}
	return frame.Render("╰"+borderDashes(fill)) + badge + frame.Render(borderDashes(minRightDashes)+"╯")
}

// boxBottomBorderNote is boxBottomBorder with a Label note in place of the hotkey badge, for a card
// that has no key and says why; a width too narrow for the note gives the plain border.
func boxBottomBorderNote(note string, width int, frame lipgloss.Style) string {
	const minRightDashes, minLeftDashes = 3, 1
	text := theme.Label.Render(" " + note + " ")
	fill := width - 2 - lipgloss.Width(text) - minRightDashes
	if fill < minLeftDashes {
		return frame.Render("╰" + borderDashes(width-2) + "╯")
	}
	return frame.Render("╰"+borderDashes(fill)) + text + frame.Render(borderDashes(minRightDashes)+"╯")
}

// boxTopBorderHotkey builds the ╭─ label ─…─ (x) ───╮ row at exactly width cells: boxTopBorder with
// the hotkey on the right, where boxBottomBorder puts it. A box whose height follows its content
// carries its key here, because its top border stays in view when the pane scrolls (lif bt-oox1).
// A width that cannot hold label, badge and the minimum dashes gives the plain boxTopBorder.
func boxTopBorderHotkey(label, hotkey string, width int, frame lipgloss.Style) string {
	if hotkey == "" {
		return boxTopBorder(label, width, frame)
	}
	const minRightDashes, minLeftDashes = 3, 1
	labelText := clampVisible(label, width-6)
	badge := hotkeyBadge(hotkey)
	fill := width - 2 - (2 + lipgloss.Width(labelText) + 1) - lipgloss.Width(badge) - minRightDashes
	if fill < minLeftDashes {
		return boxTopBorder(label, width, frame)
	}
	labelSeg := frame.Render("─ ") + lipgloss.NewStyle().Foreground(theme.Subtext).Render(labelText) + frame.Render(" ")
	return frame.Render("╭") + labelSeg + frame.Render(borderDashes(fill)) + badge + frame.Render(borderDashes(minRightDashes)+"╮")
}

// dropdownBox renders the three-line widget in exactly width cells: the label in the top border,
// the (already styled) value and, for a box whose value comes from a menu, a ▾ inside. A focused box
// has the accent frame.
func dropdownBox(label, value string, width int, focused, menu bool) string {
	if width < 8 {
		width = 8
	}
	borderColor := theme.BorderIdle
	if focused {
		borderColor = theme.BorderFocus
	}
	frame := lipgloss.NewStyle().Foreground(borderColor)

	inner := width - 6
	val := clampVisible(value, inner)
	pad := max(inner-lipgloss.Width(val), 0)
	arrow := " "
	if menu {
		arrow = theme.Chevron.Render("▾")
	}
	mid := frame.Render("│") + " " + val + strings.Repeat(" ", pad) + " " + arrow + " " + frame.Render("│")
	bot := frame.Render("╰") + frame.Render(borderDashes(width-2)) + frame.Render("╯")
	return boxTopBorder(label, width, frame) + "\n" + mid + "\n" + bot
}

// gridColWidths is the width of each of n columns that fill width cells with boxGap between
// them; the remainder goes to the first columns.
func gridColWidths(n, width int) []int {
	if n <= 0 {
		return nil
	}
	avail := width - (n-1)*boxGap
	widths := make([]int, n)
	for i := range widths {
		widths[i] = avail / n
		if i < avail%n {
			widths[i]++
		}
	}
	return widths
}

// gridCell is one column of gridRow.
type gridCell struct{ label, value string }

// gridRow renders cells as the first boxes of a row of cols equal columns spanning width cells, so
// every screen's filter row has the same box width; focusedCol is the column with the focus frame,
// inertCol the column whose menu does not act (no ▾), -1 for none.
func gridRow(cells []gridCell, cols, width, focusedCol, inertCol int) string {
	widths := gridColWidths(cols, width)
	var row string
	for i, c := range cells {
		box := dropdownBox(c.label, c.value, widths[i], i == focusedCol, i != inertCol)
		if i == 0 {
			row = box
			continue
		}
		row = lipgloss.JoinHorizontal(lipgloss.Top, row, " \n \n ", box)
	}
	return row
}
