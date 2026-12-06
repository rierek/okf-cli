// Cards shared by the preview panes of every view: a head card with a badge, rows of single-line cells,
// cards of wrapped text, of one value per line and of labelled fields. A card is a titled box whose
// label stands in its top border; the keys of an editable card stand in its border too.

package tui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// cardStackW is the card width below which the cards of a row stack one per line.
const cardStackW = 64

// valueSep joins several values in a row card.
const valueSep = " · "

// boxTopBorderBadge is boxTopBorder with the styled, non-empty badge right before the corner; a
// badge too wide for the border ends in "…", and a border too narrow for even that is plain
// boxTopBorder.
func boxTopBorderBadge(label, badge string, width int, frame lipgloss.Style) string {
	badgeW := ansi.StringWidth(badge)
	if width < badgeW+9 {
		if width < 12 {
			return boxTopBorder(label, width, frame)
		}
		badge = ansi.Truncate(badge, width-9, "…")
		badgeW = ansi.StringWidth(badge)
	}
	labelText := truncate(label, max(width-badgeW-9, 0))
	labelSeg := frame.Render("─ ") + theme.Label.Render(labelText) + frame.Render(" ")
	fill := width - 2 - (2 + ansi.StringWidth(labelText) + 1) - (1 + badgeW + 2)
	return frame.Render("╭") + labelSeg + frame.Render(borderDashes(fill)+" ") + badge + frame.Render(" ─╮")
}

// card is one card of a preview pane: its label in the top border and its content lines.
type card struct {
	label string
	lines []string
}

// cardName is the label of a card before a count (`References · 2`).
func cardName(label string) string {
	name, _, _ := strings.Cut(label, valueSep)
	return name
}

// cardFocus is the card that holds the focus: its label, and for a card that holds several fields
// the name of the focused one. The zero value is no focus.
type cardFocus struct{ label, sub string }

// mark is the label a card shows in its top border and the style of its frame: a card with the
// focus marks its label with ▸ (and names the focused field) in the accent frame (VIS-12).
func (f cardFocus) mark(label string) (string, lipgloss.Style) {
	if f.label == "" || cardName(label) != f.label {
		return label, cardFrame()
	}
	label = "▸ " + label
	if f.sub != "" {
		label += " › " + f.sub
	}
	return label, lipgloss.NewStyle().Foreground(theme.BorderFocus)
}

// box is the card in w cells as lines, its keys from hot by the label before a count (`References
// · 2`); its height follows its content, so the keys go into the top border (R5).
func (c card) box(hot map[string]string, focus cardFocus, w int) []string {
	label, frame := focus.mark(c.label)
	return strings.Split(panelBoxFramed(boxTopBorderHotkey(label, hot[cardName(c.label)], max(w, 8), frame), "", strings.Join(c.lines, "\n"), w, frame), "\n")
}

// cutLines keeps at most n lines (n ≥ 1); a cut text ends in "…" within w cells.
func cutLines(lines []string, n, w int) []string {
	if len(lines) <= n {
		return lines
	}
	lines = slices.Clone(lines[:n])
	lines[n-1] = ansi.Truncate(lines[n-1], w-1, "") + "…"
	return lines
}

// headBox is the head card of a pane: name in the header style, then handle on the same line; the
// handle goes to a line of its own when both do not fit on one, and a line still too long ends in
// "…". label stands in the top border, a non-empty badge right of it, a non-empty hotkey in the
// bottom border.
func headBox(name, handle, label, badge, hotkey string, w int) string {
	w = max(w, 8)
	content := theme.Header.Render(truncate(name, w-4))
	if handle != "" {
		if ansi.StringWidth(name+valueSep+handle) <= w-4 {
			content += valueSep + handle
		} else {
			content += "\n" + truncate(handle, w-4)
		}
	}
	top := boxTopBorder(label, w, cardFrame())
	if badge != "" {
		top = boxTopBorderBadge(label, badge, w, cardFrame())
	}
	return panelBoxWith(top, boxBottomBorder(hotkey, w, cardFrame()), content, w)
}

// cellMarks are what the cells of a row carry in their borders, by cell label. The zero value is a
// row of read-only cells.
type cellMarks struct {
	keys  map[string]string // the key of an editable cell, in its bottom border
	notes map[string]string // the Label note of a locked cell, in place of its key
	menus []string          // the editable cells whose key opens a value menu: only they end in ▾
}

// rowCards draws cells as one row of single-line cards in w cells; below cardStackW the cards stack
// one per line.
func rowCards(cells []gridCell, marks cellMarks, focus cardFocus, w int) []string {
	if w < cardStackW {
		var out []string
		for _, c := range cells {
			out = append(out, strings.Split(cellCard(c, marks, focus, w), "\n")...)
		}
		return out
	}
	widths := gridColWidths(len(cells), w)
	boxes := make([]string, 0, 2*len(cells))
	for i, c := range cells {
		if i > 0 {
			boxes = append(boxes, " \n \n ")
		}
		boxes = append(boxes, cellCard(c, marks, focus, widths[i]))
	}
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, boxes...), "\n")
}

// cellCard is one single-line card of a row in w cells. An editable cell has a fixed height, so its
// key goes into the bottom border (R5); a cell with a value menu ends its value line in ▾. A locked
// cell without a key carries its note there instead. A value too long for the card ends in "…".
func cellCard(c gridCell, marks cellMarks, focus cardFocus, w int) string {
	w = max(w, 8)
	key, note := marks.keys[c.label], marks.notes[c.label]
	label, frame := focus.mark(c.label)
	if key == "" {
		bot := ""
		if note != "" {
			bot = boxBottomBorderNote(note, w, frame)
		}
		return panelBoxFramed(boxTopBorder(label, w, frame), bot, truncate(c.value, w-4), w, frame)
	}
	content := truncate(c.value, w-4)
	if slices.Contains(marks.menus, c.label) {
		val := truncate(c.value, w-6)
		content = val + strings.Repeat(" ", max(w-6-ansi.StringWidth(val), 0)) + " " + theme.Chevron.Render("▾")
	}
	return panelBoxFramed(boxTopBorder(label, w, frame), boxBottomBorder(key, w, frame), content, w, frame)
}

// textCard is a card of wrapped text; no text shows as a dash.
func textCard(label, text string, w int) card {
	if text == "" {
		return card{label, []string{"-"}}
	}
	return card{label, strings.Split(wrapText(text, w), "\n")}
}

// listCard is a card of one value per line at text width w; a longer value ends in "…", no value
// shows as a dash.
func listCard(label string, values []string, w int) card {
	if len(values) == 0 {
		return card{label, []string{"-"}}
	}
	lines := make([]string, len(values))
	for i, v := range values {
		lines[i] = truncate(v, w)
	}
	return card{label, lines}
}

// fieldsCard is a card of labelled fields at text width w, one value per line under a label column
// as wide as the longest label; a field without values shows a dash.
func fieldsCard(label string, w int, fields ...field) card {
	labelW := 0
	for _, f := range fields {
		labelW = max(labelW, len(f.label)+2)
	}
	var lines []string
	for _, f := range fields {
		if len(f.values) == 0 {
			f.values = []string{"-"}
		}
		head := theme.Label.Render(f.label + strings.Repeat(" ", labelW-len(f.label)))
		for _, v := range f.values {
			for _, l := range strings.Split(wrapText(v, max(w-labelW, 1)), "\n") {
				lines = append(lines, head+l)
				head = strings.Repeat(" ", labelW)
			}
		}
	}
	return card{label, lines}
}

// field is one labelled field of fieldsCard.
type field struct {
	label  string
	values []string
}

// orDash is s, or a dash for an empty s: the text of a card without a value.
func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
