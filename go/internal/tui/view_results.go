package tui

import (
	"fmt"
	"slices"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// size is the terminal size, with the fallback View draws at before the first size message.
func (m model) size() (w, h int) {
	w, h = m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return w, h
}

// geometry is the outer width of the list pane and of the detail pane (0: not shown) and the
// inner height of both.
func (m model) geometry() (listW, detailW, innerH int) {
	w, h := m.size()
	_, _, avail := m.chrome(w, h)
	listW, detailW = m.layout.widths(w - 2)
	return listW, detailW, max(avail-2, 1)
}

// splitWidths splits innerW cells between a list pane and a preview pane.
func splitWidths(innerW int) (listW, detailW int) {
	listW = min(max(innerW*2/5, 24), max(innerW-24, 1))
	return listW, innerW - listW
}

// detailTextWidth is the width of the cards of the search preview.
func (m model) detailTextWidth() int {
	_, dw, _ := m.geometry()
	return previewW(dw)
}

// viewBody is the body of the search screen: the panes the layout shows, each innerH rows high
// inside its border.
func (m model) viewBody(innerH int) string {
	lw, dw, _ := m.geometry()
	var panes []string
	if lw > 0 {
		panes = append(panes, m.listPane(lw, innerH))
	}
	if dw > 0 {
		panes = append(panes, m.detailPane(dw, innerH))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, panes...)
}

// listPane is the result list: one row per hit, or a line that says why there is none.
func (m model) listPane(outerW, innerH int) string {
	s := m.search
	title := "Results"
	if s.total > len(s.hits) {
		title = fmt.Sprintf("Results · %d of %d", len(s.hits), s.total)
	}
	if len(s.hits) == 0 {
		text := "Reading the catalogue…"
		switch {
		case m.snap.err != nil && !m.snap.loaded:
			text = "Catalogue not read."
		case s.ran && s.query != "":
			text = fmt.Sprintf("No hits for %q.", s.query)
		case s.ran:
			text = "No concepts match."
		}
		return renderPane(pane{rows: []string{theme.Label.Render(text)}}, title, outerW-2, innerH, m.focus == focusList)
	}
	rowW := max(outerW-6, 1) // border, the cursor mark, and the margin renderPane keeps
	rows := make([]string, len(s.hits))
	for i, h := range s.hits {
		rows[i] = listRow(bufferMark(m.buffered(i)), h.Title, "", h.Status == statusDeprecated, rowW)
	}
	start := windowStart(len(rows), innerH, s.cursor)
	return renderPane(pane{rows: windowAround(rows, innerH, s.cursor), cursor: s.cursor - start, isList: true}, title, outerW-2, innerH, m.focus == focusList)
}

// bufferMark is the two-cell mark of a list row that is in the buffer.
func bufferMark(buffered bool) string {
	if buffered {
		return theme.Accent.Render("◆ ")
	}
	return "  "
}

// statusDeprecated is the `status` value that marks a concept as no longer current (§5.4).
const statusDeprecated = "deprecated"

// deprecatedBadge marks a deprecated row between the title and the metadata.
const deprecatedBadge = "[deprecated]"

// listRow is one list row: the two-cell mark, the title, the deprecated badge when the concept is
// deprecated, then meta in the label role. An empty meta gives the title the whole row: the search
// and buffer lists show type and bundle in their preview (D126).
func listRow(mark, title, meta string, deprecated bool, w int) string {
	w -= 2
	titleW := w
	if meta != "" {
		meta = truncate(meta, max(w/2, 1))
		titleW = max(w-ansi.StringWidth(meta)-2, 1)
	}
	badgeW := 0
	if deprecated {
		badgeW = len(deprecatedBadge) + 1
	}
	title = truncate(title, max(titleW-badgeW, 1))
	if deprecated {
		title += " " + theme.WarnText.Render(deprecatedBadge)
	}
	if meta == "" {
		return mark + title
	}
	pad := strings.Repeat(" ", max(titleW-ansi.StringWidth(title), 0)+2)
	return mark + title + pad + theme.Label.Render(meta)
}

// detailPane shows the focused hit, scrolled by the user.
func (m model) detailPane(outerW, innerH int) string {
	return previewPane("Preview", m.detailRows(previewW(outerW)), m.search.detailScroll, outerW, innerH, m.focus == focusDetail)
}

// previewW is the width of the cards in a preview pane of outer width outerW: the pane inside its
// border.
func previewW(outerW int) int { return max(outerW-2, 1) }

// previewPane is a preview pane titled title, of outer width outerW: lines scrolled down by scroll,
// at most the lines that leave the last page full.
func previewPane(title string, lines []string, scroll, outerW, innerH int, focused bool) string {
	scroll = min(scroll, max(len(lines)-innerH, 0))
	lines = slices.Clone(lines[scroll:min(len(lines), scroll+innerH)])
	for i, l := range lines {
		lines[i] = truncate(l, previewW(outerW)) // a row too wide would wrap and grow the pane
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	col := theme.BorderIdle
	if focused {
		col = theme.BorderFocus
	}
	return titledBox(lines, title, previewW(outerW), col)
}

// scrollKey applies pgdn or pgup to scroll, a preview of nRows rows in a pane of innerH rows: a
// whole page, kept inside the rows. ok is false for any other key.
func scrollKey(msg tea.KeyMsg, scroll, nRows, innerH int) (next int, ok bool) {
	page := max(innerH, 1)
	switch {
	case keybind.Matches(msg, keys.PageDown):
		return min(scroll+page, max(nRows-innerH, 0)), true
	case keybind.Matches(msg, keys.PageUp):
		return max(scroll-page, 0), true
	}
	return scroll, false
}

// lineScrollKey applies the cursor keys to scroll while a preview has the focus: up and down move
// one line, first and last jump to the ends, all kept inside the rows. ok is false for any other
// key.
func lineScrollKey(msg tea.KeyMsg, scroll, nRows, innerH int) (next int, ok bool) {
	last := max(nRows-innerH, 0)
	switch {
	case keybind.Matches(msg, keys.Down):
		return min(scroll+1, last), true
	case keybind.Matches(msg, keys.Up):
		return max(scroll-1, 0), true
	case keybind.Matches(msg, keys.Bottom):
		return last, true
	case keybind.Matches(msg, keys.Top):
		return 0, true
	}
	return scroll, false
}

// typeTone is the tone of the type badge of a concept in the head card of a preview.
const typeTone = "sky"

// detailRows are the rows of the search preview in cards w cells wide.
func (m model) detailRows(w int) []string {
	h := m.search.focused()
	if h == nil {
		return previewRows(nil, m.search.headings, w)
	}
	e := previewOf(*h)
	return previewRows(&e, m.search.headings, w)
}

// previewRows are the lines of a preview pane, cards w cells wide: the head card `Title · Bundle`
// with the type as badge; two rows of two cells, Tier | Status and Stale | Provenance; the cards
// Superseded by (a superseded concept only) and Verified (a verdict older than the last change
// only); then Tags, Path, Description, Snippet, Marker (a marker or term entry only) and Contents,
// the H2/H3 table of contents (an entry with a file only). The cards are read-only; a missing value
// shows as a dash.
func previewRows(e *bufferEntry, headings []catalogue.Heading, w int) []string {
	if e == nil {
		return []string{theme.Label.Render("(no hit selected)")}
	}
	w = max(w, 8)
	inner := w - 4
	stale := map[string]string{spec.Stale: "yes", spec.Malformed: spec.Malformed}[e.Staleness]
	if stale == "" {
		stale = "no"
	}
	status := orDash(e.Status)
	if e.Status == statusDeprecated {
		status = theme.WarnText.Render(status)
	}
	badge := ""
	if e.Type != "" {
		badge = theme.ToneBadge(typeTone).Render(" " + e.Type + " ")
	}
	rows := strings.Split(headBox(e.Title, orDash(e.Bundle), "Title · Bundle", badge, "", w), "\n")
	rows = append(rows, rowCards([]gridCell{{"Tier", orDash(e.Tier)}, {"Status", status}}, cellMarks{}, cardFocus{}, w)...)
	rows = append(rows, rowCards([]gridCell{{"Stale", stale}, {"Provenance", orDash(e.Provenance)}}, cellMarks{}, cardFocus{}, w)...)
	var cards []card
	if e.SupersededBy != "" {
		cards = append(cards, textCard("Superseded by", e.SupersededBy, inner))
	}
	if e.VerifiedBeforeChange {
		cards = append(cards, textCard("Verified", "before the last change", inner))
	}
	cards = append(cards,
		textCard("Tags", strings.Join(e.Tags, ", "), inner),
		textCard("Path", e.Abs, inner),
		textCard("Description", e.Description, inner),
		textCard("Snippet", e.Snippet, inner),
	)
	if e.Export != "" {
		cards = append(cards, textCard("Marker", strings.TrimRight(e.Export, "\n"), inner))
	}
	if e.Abs != "" { // no file, no table of contents
		toc := make([]string, len(headings))
		for i, hd := range headings {
			toc[i] = strings.Repeat("  ", hd.Level-2) + "- " + hd.Text
		}
		cards = append(cards, listCard("Contents", toc, inner))
	}
	for _, c := range cards {
		rows = append(rows, c.box(nil, cardFocus{}, w)...)
	}
	return rows
}
