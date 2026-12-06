// Frame composition from lif internal/tui/view_browse_repo.go (viewBrowseRepo, composeOverlays,
// footerBindings, View) at commit 2056715, adapted. Written, not copied.

package tui

import (
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rierek/okf-cli/go/internal/tui/theme"
)

// View renders the screen, the open overlay over it and the toast over both.
func (m model) View() string {
	w, h := m.size()
	screen := m.viewSearch(w, h)
	if m.screen == screenBuffer {
		screen = m.viewBuffer(w, h)
	}
	if m.isFacet() {
		screen = m.viewCatalogue(w, h)
	}
	if m.screen == screenGlossary {
		screen = m.viewGlossary(w, h)
	}
	return m.renderToast(m.composeOverlays(screen, w, h))
}

// composeOverlays draws the open overlay centered over the screen.
func (m model) composeOverlays(out string, w, h int) string {
	switch m.overlay {
	case overlayHelp:
		out = placeOverlay(out, m.helpBox(), w, h)
	case overlayConfirm:
		out = placeOverlay(out, m.confirmBox(), w, h)
	case overlayText:
		out = placeOverlay(out, m.textBox(), w, h)
	case overlayFilterMenu:
		out = placeOverlay(out, m.filterMenuBox(), w, h)
	case overlayRefresh:
		out = placeOverlay(out, m.refreshBox(), w, h)
	case overlayRoot:
		out = placeOverlay(out, m.rootMenuBox(), w, h)
	case overlayAgents:
		out = placeOverlay(out, m.agentsBox(), w, h)
	case overlayPalette:
		out = placeOverlay(out, m.paletteBox(), w, h)
	case overlayValueMenu:
		out = placeOverlay(out, m.valueMenuBox(), w, h)
	case overlayFieldConfirm:
		out = placeOverlay(out, m.fieldConfirmBox(), w, h)
	case overlayGlossary:
		out = placeOverlay(out, m.glossaryDialogBox(), w, h)
	}
	return out
}

// footerBindings are the key hints of the footer: the keys that act in the current state.
func (m model) footerBindings() []keybind.Binding {
	if m.screen == screenGlossary {
		return m.glossaryFooter()
	}
	if m.isFacet() {
		body, rows := m.focus == focusList || m.focus == focusDetail, len(m.facet().rows)
		return pick([]binding{
			{keys.ToastDismiss, m.escDismissesToast()},
			{relabel(keys.Run, "list"), m.inInput()},
			{keys.FacetApply, body && rows > 0},
			{keys.Down, body && rows > 0},
			{keys.LayoutNext, body},
			{keys.Search, !m.inInput()},
			{keys.FocusIn, len(m.focusStops()) > 1},
			{keys.Back, m.escStep() != escNone},
		})
	}
	if m.screen == screenBuffer {
		n := len(m.buf.entries)
		return pick([]binding{ // short labels: the keys fit one line at 100 cells
			{keys.ToastDismiss, m.escDismissesToast()},
			{keys.Down, n > 0},
			{relabel(keys.LayoutNext, "layout"), true},
			{keys.Note, n > 0},
			{relabel(keys.BufferDrop, "remove"), n > 0},
			{relabel(keys.BufferClear, "clear"), n > 0},
			{relabel(keys.Send, "send"), n > 0},
			{relabel(keys.Copy, "copy"), n > 0},
			{keys.FocusIn, len(m.focusStops()) > 1},
			{keys.Back, m.escStep() != escNone},
		})
	}
	body := m.focus == focusList || m.focus == focusDetail
	hit := body && m.search.focused() != nil
	return pick([]binding{
		{keys.ToastDismiss, m.escDismissesToast()},
		{keys.Run, m.inInput()},
		{keys.Open, m.focus == focusFilter},
		{keys.FieldNext, m.focus == focusFilter},
		{keys.Down, body && len(m.search.hits) > 0},
		{keys.LayoutNext, body},
		{keys.Edit, hit},
		{keys.BufferToggle, hit},
		{keys.Note, hit},
		{keys.Task, hit},
		{keys.Send, !m.inInput() && len(m.buf.entries) > 0},
		{keys.Copy, !m.inInput() && len(m.buf.entries) > 0},
		{keys.FocusIn, len(m.focusStops()) > 1},
		{keys.FocusOut, len(m.focusStops()) > 1},
		{keys.Search, !m.inInput()},
		{keys.Filter, !m.inInput()},
		{keys.FilterClear, !m.inInput() && m.filters.active()},
		{keys.Refresh, !m.inInput()},
		{keys.Back, m.escStep() != escNone},
	})
}

// binding is a key hint and whether it acts in the current state.
type binding struct {
	b   keybind.Binding
	act bool
}

// pick keeps the hints that act.
func pick(cands []binding) []keybind.Binding {
	var out []keybind.Binding
	for _, c := range cands {
		if c.act {
			out = append(out, c.b)
		}
	}
	return out
}

// header is the first line: the primary root (" +N" for N more selected roots) and the screen
// title at the left, the buffer count, the index dots and the global key hints at the right. A
// root too long for the line shows its tail behind "…", so the header never wraps.
func (m model) header(innerW int) string {
	title := screenTitles[m.screen]
	right := m.dots() + "  " + m.bufferCount() + "  " + renderBindings(globalBindings(m.inInput()))
	// The left side is "> root: title" and one gap cell.
	more := moreRoots(m.roots)
	room := innerW - lipgloss.Width(right) - lipgloss.Width("> : "+title+more) - 1
	full := tildePath(m.root)
	root := full
	if w := lipgloss.Width(root); room >= 1 && w > room {
		// A wide cluster on the cut stays whole, so cut one cell more until the root fits.
		for cut := w - room + 1; lipgloss.Width(root) > room; cut++ {
			root = ansi.TruncateLeft(full, cut, "…")
		}
	}
	return breadcrumb(root+more, title, right, innerW)
}

// queryRows is the height of the query box: its text row and the two border rows.
const queryRows = 3

// chrome is the frame around the body: the header, the footer and the rows left for the body
// panes, borders included: the frame without header, query box, filter bar, footer and the two
// dividers.
func (m model) chrome(w, h int) (head, foot string, avail int) {
	innerW := w - 2
	head = m.header(innerW)
	foot = footer(renderBindings(m.footerBindings()), innerW)
	return head, foot, h - 2 - lipgloss.Height(head) - 1 - queryRows - 1 - filterBarHeight - lipgloss.Height(foot)
}

// queryBox is the query field in a titled rounded border of outer width outerW: teal while it has
// focus. While a search runs the indicator stands at the right end of the text row.
func (m model) queryBox(outerW int) string {
	inner := outerW - 2
	switch m.screen {
	case screenGlossary:
		m.query = m.gloss.input
	case screenTags, screenTypes:
		m.query = m.facet().input
	}
	m.query.Width = max(inner-lipgloss.Width(m.query.Prompt)-1, 1)
	row := m.query.View()
	if m.search.running && m.screen == screenSearch {
		indicator := m.search.spinner.View() + " searching"
		m.query.Width = max(m.query.Width-lipgloss.Width(indicator)-1, 1)
		row = m.query.View() + " " + indicator
	}
	col := theme.BorderIdle
	if m.focus == focusQuery {
		col = theme.BorderFocus
	}
	return titledBox([]string{row}, "Query", inner, col)
}

// viewSearch is the search screen: header, query field, result list and detail pane, footer, all
// in the outer frame of w×h cells.
func (m model) viewSearch(w, h int) string {
	innerW := w - 2
	head, foot, avail := m.chrome(w, h)
	div := theme.Dim.Render(strings.Repeat("─", innerW))
	body := m.viewBody(max(avail-2, 1))

	content := head + "\n" + div + "\n" + m.queryBox(innerW) + "\n" + m.filterBar(innerW) + "\n" + body + "\n" + div + "\n" + foot
	return outerBorder(content, innerW)
}
