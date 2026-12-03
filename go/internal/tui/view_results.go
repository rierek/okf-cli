package tui

import (
	"fmt"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// layoutMode is what the body of the search screen shows; `v` steps through the modes.
type layoutMode int

const (
	layoutSplit  layoutMode = iota // result list at the left, detail pane at the right
	layoutList                     // result list at full width
	layoutDetail                   // detail pane of the focused hit at full width
	layoutCount
)

func (m model) nextLayout(back bool) model {
	step := layoutMode(1)
	if back {
		step = layoutCount - 1
	}
	m.layout = (m.layout + step) % layoutCount
	return m
}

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
	innerW := w - 2
	_, _, avail := m.chrome(w, h)
	innerH = max(avail-2, 1)
	switch m.layout {
	case layoutList:
		return innerW, 0, innerH
	case layoutDetail:
		return 0, innerW, innerH
	}
	listW, detailW = splitWidths(innerW)
	return listW, detailW, innerH
}

// splitWidths splits innerW cells between a list pane and a preview pane.
func splitWidths(innerW int) (listW, detailW int) {
	listW = min(max(innerW*2/5, 24), max(innerW-24, 1))
	return listW, innerW - listW
}

// detailTextWidth is the width of a detail row: the pane without its border and the margin
// renderPane keeps.
func (m model) detailTextWidth() int {
	_, dw, _ := m.geometry()
	return max(dw-4, 1)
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
	if len(s.hits) == 0 {
		rows := []string{theme.Muted.Render("No search yet."), theme.Muted.Render("Type a query, press enter.")}
		if s.ran {
			rows = []string{theme.Muted.Render(fmt.Sprintf("No hits for %q.", s.query))}
		}
		return renderPane(pane{rows: rows}, "Results", outerW-2, innerH, m.focus == focusList)
	}
	rowW := max(outerW-6, 1) // border, the cursor mark, and the margin renderPane keeps
	rows := make([]string, len(s.hits))
	for i, h := range s.hits {
		rows[i] = listRow(bufferMark(m.buffered(i)), h.Title, h.Type, h.Bundle, h.Status == statusDeprecated, rowW)
	}
	start := windowStart(len(rows), innerH, s.cursor)
	return renderPane(pane{rows: windowAround(rows, innerH, s.cursor), cursor: s.cursor - start, isList: true}, "Results", outerW-2, innerH, m.focus == focusList)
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
// deprecated, then type and bundle dimmed.
func listRow(mark, title, typ, bundle string, deprecated bool, w int) string {
	w -= 2
	meta := truncate(typ+" · "+bundle, max(w/2, 1))
	titleW := max(w-ansi.StringWidth(meta)-2, 1)
	badgeW := 0
	if deprecated {
		badgeW = len(deprecatedBadge) + 1
	}
	title = truncate(title, max(titleW-badgeW, 1))
	pad := strings.Repeat(" ", max(titleW-badgeW-ansi.StringWidth(title), 0)+2)
	if deprecated {
		title += " " + lipgloss.NewStyle().Foreground(theme.Yellow).Render(deprecatedBadge)
	}
	return mark + title + pad + theme.Muted.Render(meta)
}

// detailPane shows the focused hit, scrolled by the user.
func (m model) detailPane(outerW, innerH int) string {
	return previewPane(m.detailRows(max(outerW-4, 1)), m.search.detailScroll, outerW, innerH)
}

// previewPane is a preview pane of outer width outerW: rows scrolled down by scroll, at most the
// rows that leave the last page full.
func previewPane(rows []string, scroll, outerW, innerH int) string {
	scroll = min(scroll, max(len(rows)-innerH, 0))
	return renderPane(pane{rows: rows[scroll:]}, "Preview", outerW-2, innerH, false)
}

// scrollKey applies ctrl+d or ctrl+u to scroll, a preview of nRows rows in a pane of innerH rows:
// half a page, kept inside the rows. ok is false for any other key.
func scrollKey(msg tea.KeyMsg, scroll, nRows, innerH int) (next int, ok bool) {
	page := max(innerH/2, 1)
	switch {
	case keybind.Matches(msg, keys.DetailDown):
		return min(scroll+page, max(nRows-innerH, 0)), true
	case keybind.Matches(msg, keys.DetailUp):
		return max(scroll-page, 0), true
	}
	return scroll, false
}

const detailLabelW = 12

// detailField is one `label  value` block; a long value wraps under its own first line.
func detailField(label, value string, w int) []string {
	lines := strings.Split(wrapText(value, max(w-detailLabelW, 1)), "\n")
	out := make([]string, len(lines))
	for i, l := range lines {
		head := strings.Repeat(" ", detailLabelW)
		if i == 0 {
			head = theme.Muted.Render(fmt.Sprintf("%-*s", detailLabelW, label))
		}
		out[i] = head + l
	}
	return out
}

// detailRows are the rows of the search preview at text width w.
func (m model) detailRows(w int) []string {
	h := m.search.focused()
	if h == nil {
		return previewRows(nil, m.search.headings, w)
	}
	e := previewOf(*h)
	return previewRows(&e, m.search.headings, w)
}

// previewRows are the rows of a preview pane at text width w: the metadata of entry e, its absolute
// path, description, snippet and the H2/H3 table of contents.
func previewRows(e *bufferEntry, headings []catalogue.Heading, w int) []string {
	if e == nil {
		return []string{theme.Muted.Render("(no hit selected)")}
	}
	or := func(s, none string) string {
		if s == "" {
			return none
		}
		return s
	}
	stale := map[string]string{spec.Stale: "yes", spec.Malformed: spec.Malformed}[e.Staleness]
	if stale == "" {
		stale = "no"
	}
	tier := or(e.Tier, "-")
	if e.VerifiedBeforeChange {
		tier += " (verified before the last change)"
	}
	rows := []string{theme.Header.Render(truncate(e.Title, w))}
	rows = append(rows, detailField("type", or(e.Type, "-"), w)...)
	rows = append(rows, detailField("bundle", e.Bundle, w)...)
	rows = append(rows, detailField("tags", or(strings.Join(e.Tags, ", "), "-"), w)...)
	rows = append(rows, detailField("provenance", e.Provenance, w)...)
	rows = append(rows, detailField("tier", tier, w)...)
	rows = append(rows, detailField("stale", stale, w)...)
	if status := e.statusText(); status != "" {
		rows = append(rows, detailField("status", status, w)...)
	}
	if e.Abs != "" {
		rows = append(rows, detailField("path", e.Abs, w)...)
	}
	rows = append(rows, detailField("description", or(e.Description, "-"), w)...)
	rows = append(rows, detailField("snippet", or(e.Snippet, "-"), w)...)
	if e.Export != "" {
		rows = append(rows, detailField("marker", strings.TrimRight(e.Export, "\n"), w)...)
	}
	if e.Abs == "" { // no file, no table of contents
		return rows
	}
	rows = append(rows, "", theme.Muted.Render("Contents"))
	if len(headings) == 0 {
		rows = append(rows, theme.Muted.Render("(no H2 or H3 headings)"))
	}
	for _, hd := range headings {
		rows = append(rows, strings.Repeat("  ", hd.Level-2)+"- "+hd.Text)
	}
	return rows
}
