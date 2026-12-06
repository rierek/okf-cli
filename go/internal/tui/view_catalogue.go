// The tags and types views: the values of the catalogue as a list with a live filter, and the
// concepts of the value under the cursor as a preview. Both read the snapshot of the root, and the
// descriptions of the types from TYPES.md (as `okf info` reads it); enter makes the value under
// the cursor the filter of the search.

package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rierek/okf-cli/go/internal/info"
	"github.com/rierek/okf-cli/go/internal/tui/theme"
)

// notInTypes is the description of a type the concepts use and TYPES.md does not list.
const notInTypes = "(not in TYPES.md)"

// facetRow is one value of the list: a tag or a type, with the concepts that carry it, as indexes
// into the snapshot.
type facetRow struct {
	name, desc string
	hits       []int
}

// matchText is the text the filter field matches: the name of a tag, the name and the description
// of a type.
func (r facetRow) matchText(s screenKind) string {
	if s == screenTypes {
		return r.name + " " + r.desc
	}
	return r.name
}

// catalogueView is the state of the tags view or of the types view: the filter field, the rows
// it leaves, the cursor over them and the scroll of the preview.
type catalogueView struct {
	input  textinput.Model
	rows   []facetRow
	cursor int
	scroll int

	typeDefs     []info.TypeDef // types view: TYPES.md of the root
	typesMissing bool           // types view: no selected root has a TYPES.md
}

func newCatalogueView() catalogueView {
	in := textinput.New()
	in.Prompt = "/ "
	in.Placeholder = "filter"
	in.PromptStyle = theme.Accent
	in.PlaceholderStyle = theme.Placeholder
	return catalogueView{input: in}
}

// isFacet reports whether the screen is the tags view or the types view.
func (m model) isFacet() bool { return m.screen == screenTags || m.screen == screenTypes }

// facet is the state of the open tags or types view.
func (m model) facet() catalogueView {
	if m.screen == screenTypes {
		return m.types
	}
	return m.tags
}

// withFacet stores v as the state of the open tags or types view.
func (m model) withFacet(v catalogueView) model {
	if m.screen == screenTypes {
		m.types = v
	} else {
		m.tags = v
	}
	return m
}

// blurInputs takes the focus from every text input of the screens.
func (m model) blurInputs() model {
	m.query.Blur()
	m.gloss.input.Blur()
	m.tags.input.Blur()
	m.types.input.Blur()
	return m
}

// loadFacet opens the tags or the types view: the types read the TYPES.md of every selected root
// (a type two roots register keeps the entry of the first), then the rows are built from the
// snapshot. The screen of m is the view that opens.
func (m model) loadFacet() (model, error) {
	v := m.facet()
	if m.screen == screenTypes {
		v.typeDefs, v.typesMissing = nil, true
		for _, r := range m.roots {
			defs, ok, err := info.Types(r)
			if err != nil {
				return m, inRoot(m.roots, r, err)
			}
			earlier := v.typeDefs[:len(v.typeDefs):len(v.typeDefs)]
			for _, d := range defs {
				if !slices.ContainsFunc(earlier, func(t info.TypeDef) bool { return t.Name == d.Name }) {
					v.typeDefs = append(v.typeDefs, d)
				}
			}
			v.typesMissing = v.typesMissing && !ok
		}
	}
	return m.withFacet(v).rebuildFacet(), nil
}

// rebuildFacet builds the rows of the open view again from the snapshot and the filter text, and
// keeps the cursor inside them.
func (m model) rebuildFacet() model {
	v := m.facet()
	byValue := map[string][]int{}
	for i, h := range m.snap.hits {
		if m.screen == screenTypes {
			if h.Type != "" {
				byValue[h.Type] = append(byValue[h.Type], i)
			}
			continue
		}
		for _, tag := range h.Tags {
			if hits := byValue[tag]; len(hits) == 0 || hits[len(hits)-1] != i { // a repeated tag counts once
				byValue[tag] = append(hits, i)
			}
		}
	}
	var rows []facetRow
	if m.screen == screenTypes { // TYPES.md order, then the types it does not list by name
		for _, d := range v.typeDefs {
			rows = append(rows, facetRow{d.Name, d.Description, byValue[d.Name]})
			delete(byValue, d.Name)
		}
		rest := len(rows)
		for name, hits := range byValue {
			rows = append(rows, facetRow{name, notInTypes, hits})
		}
		sort.Slice(rows[rest:], func(i, j int) bool { return rows[rest+i].name < rows[rest+j].name })
	} else { // most used first
		for name, hits := range byValue {
			rows = append(rows, facetRow{name: name, hits: hits})
		}
		sort.Slice(rows, func(i, j int) bool {
			if a, b := len(rows[i].hits), len(rows[j].hits); a != b {
				return a > b
			}
			return rows[i].name < rows[j].name
		})
	}
	if q := strings.TrimSpace(v.input.Value()); q != "" {
		rows = slices.DeleteFunc(rows, func(r facetRow) bool { return !entryMatch(q, r.matchText(m.screen)) })
	}
	v.rows = rows
	v.cursor = min(v.cursor, max(len(rows)-1, 0))
	return m.withFacet(v)
}

// facetBody is the outer widths of the list pane and of the preview pane (0: not shown) and the
// inner height of both. The screen has no filter bar.
func (m model) facetBody() (listW, detailW, innerH int) {
	w, h := m.size()
	_, _, avail := m.chrome(w, h)
	listW, detailW = m.layout.widths(w - 2)
	return listW, detailW, max(avail+filterBarHeight-2, 1)
}

// keyCatalogue handles the keys of the tags and types views outside the filter field: enter makes
// the value under the cursor the filter of the search; the list takes the cursor keys, the
// focused preview scrolls, and pgup and pgdn scroll the preview from the list.
func (m model) keyCatalogue(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := m.facet()
	if keybind.Matches(msg, keys.FacetApply) {
		return m.applyFacetRow()
	}
	_, dw, innerH := m.facetBody()
	n := len(m.facetPreviewRows(previewW(dw)))
	if scroll, ok := scrollKey(msg, v.scroll, n, innerH); ok {
		v.scroll = scroll
	} else if m.focus == focusDetail {
		v.scroll, _ = lineScrollKey(msg, v.scroll, n, innerH)
	} else {
		last := max(len(v.rows)-1, 0)
		moved := v.cursor
		switch {
		case keybind.Matches(msg, keys.Up):
			moved = max(v.cursor-1, 0)
		case keybind.Matches(msg, keys.Down):
			moved = min(v.cursor+1, last)
		case keybind.Matches(msg, keys.Top):
			moved = 0
		case keybind.Matches(msg, keys.Bottom):
			moved = last
		}
		if moved != v.cursor {
			v.cursor, v.scroll = moved, 0
		}
	}
	return m.withFacet(v), nil
}

// keyFacetQuery handles a key while the filter field has the focus: enter moves to the list, tab
// and shift+tab step the focus ring; every other key goes to the field, and a changed text
// filters the list at once.
func (m model) keyFacetQuery(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keybind.Matches(msg, keys.FocusIn):
		return m.stepFocus(1)
	case keybind.Matches(msg, keys.FocusOut):
		return m.stepFocus(-1)
	case keybind.Matches(msg, keys.Run):
		return m.setFocus(focusList)
	}
	v := m.facet()
	before := v.input.Value()
	var cmd tea.Cmd
	v.input, cmd = v.input.Update(msg)
	m = m.withFacet(v)
	if v.input.Value() != before {
		m = m.clearFacetPosition().rebuildFacet()
	}
	return m, cmd
}

// refreshFacet builds the rows again after the snapshot changed and keeps the cursor and the
// preview scroll on the value they were on; a value that is gone puts both at the top.
func (m model) refreshFacet() model {
	v := m.facet()
	name := ""
	if v.cursor < len(v.rows) {
		name = v.rows[v.cursor].name
	}
	m = m.rebuildFacet()
	v = m.facet()
	if i := slices.IndexFunc(v.rows, func(r facetRow) bool { return r.name == name }); i >= 0 && name != "" {
		v.cursor = i
	} else {
		v.cursor, v.scroll = 0, 0
	}
	return m.withFacet(v)
}

// clearFacetPosition puts the cursor on the first row and the preview at its top.
func (m model) clearFacetPosition() model {
	v := m.facet()
	v.cursor, v.scroll = 0, 0
	return m.withFacet(v)
}

// clearFacetInput empties the filter field of the open view and shows every row.
func (m model) clearFacetInput() model {
	v := m.facet()
	v.input.SetValue("")
	return m.withFacet(v).clearFacetPosition().rebuildFacet()
}

// applyFacetRow makes the value under the cursor the filter of the search; with no row it does
// nothing.
func (m model) applyFacetRow() (tea.Model, tea.Cmd) {
	v := m.facet()
	if v.cursor >= len(v.rows) {
		return m, nil
	}
	field := fieldTag
	if m.screen == screenTypes {
		field = fieldType
	}
	return m.applyFacet(field, v.rows[v.cursor].name)
}

// viewCatalogue is the tags or types screen: header, filter field, list and preview, footer, in
// the outer frame of w×h cells.
func (m model) viewCatalogue(w, h int) string {
	innerW := w - 2
	head, foot, _ := m.chrome(w, h)
	lw, dw, innerH := m.facetBody()
	var panes []string
	if lw > 0 {
		panes = append(panes, m.facetList(lw, innerH))
	}
	if dw > 0 {
		panes = append(panes, m.facetPreview(dw, innerH))
	}
	div := theme.Dim.Render(strings.Repeat("─", innerW))
	content := head + "\n" + div + "\n" + m.queryBox(innerW) + "\n" + lipgloss.JoinHorizontal(lipgloss.Top, panes...) + "\n" + div + "\n" + foot
	return outerBorder(content, innerW)
}

// facetList is the list: a tag is its name and count, a type its name, count and description, in
// columns; or a line that says why there is no row.
func (m model) facetList(outerW, innerH int) string {
	v := m.facet()
	title := fmt.Sprintf("%s · %d", screenTitles[m.screen], len(v.rows))
	focused := m.focus == focusList
	var note []string // the first row of the types list, no value: it cannot hold the cursor
	if m.screen == screenTypes && v.typesMissing {
		note = []string{theme.Label.Render("(missing: TYPES.md)")}
	}
	if len(v.rows) == 0 {
		return renderPane(pane{rows: append(note, theme.Label.Render(m.facetEmptyText()))}, title, outerW-2, innerH, focused)
	}
	nameW, countW := 0, 0
	for _, r := range v.rows {
		nameW = max(nameW, ansi.StringWidth(r.name))
		countW = max(countW, len(fmt.Sprint(len(r.hits))))
	}
	rows := make([]string, len(v.rows))
	for i, r := range v.rows {
		rows[i] = theme.Accent.Render(padRight(r.name, nameW)) + "  " + theme.Label.Render(fmt.Sprintf("%*d", countW, len(r.hits)))
		if r.desc != "" {
			rows[i] += "  " + theme.Label.Render(r.desc)
		}
	}
	rows = append(note, rows...)
	at := v.cursor + len(note)
	start := windowStart(len(rows), innerH, at)
	return renderPane(pane{rows: windowAround(rows, innerH, at), cursor: at - start, isList: true}, title, outerW-2, innerH, focused)
}

// facetEmptyText says why the list has no row.
func (m model) facetEmptyText() string {
	v := m.facet()
	switch {
	case m.snap.err != nil && !m.snap.loaded:
		return "Catalogue not read."
	case !m.snap.loaded:
		return "Reading the catalogue…"
	case strings.TrimSpace(v.input.Value()) != "":
		return "No " + strings.ToLower(screenTitles[m.screen]) + " match."
	}
	return "No " + strings.ToLower(screenTitles[m.screen]) + " found."
}

// facetPreview is the preview pane: the concepts of the value under the cursor.
func (m model) facetPreview(outerW, innerH int) string {
	title := "Concepts"
	if v := m.facet(); v.cursor < len(v.rows) {
		title += " · " + v.rows[v.cursor].name
	}
	return previewPane(title, m.facetPreviewRows(previewW(outerW)), m.facet().scroll, outerW, innerH, m.focus == focusDetail)
}

// facetPreviewRows are the lines of the preview in a pane w cells wide: the Description card of a
// type, then one row per concept that carries the value.
func (m model) facetPreviewRows(w int) []string {
	v := m.facet()
	if v.cursor >= len(v.rows) {
		return []string{theme.Label.Render("(nothing selected)")}
	}
	r := v.rows[v.cursor]
	var rows []string
	if m.screen == screenTypes {
		rows = textCard("Description", r.desc, w-4).box(nil, cardFocus{}, w)
	}
	buffered := map[string]bool{} // the buffer entries of the listed files, by the path of the snapshot
	for _, e := range m.buf.entries {
		buffered[e.Abs] = true
	}
	for _, i := range r.hits {
		h := m.snap.hits[i]
		rows = append(rows, listRow(bufferMark(buffered[h.Abs]), h.Title, h.Type+" · "+h.Bundle, h.Status == statusDeprecated, w-2))
	}
	if len(r.hits) == 0 {
		rows = append(rows, theme.Label.Render("(no concept)"))
	}
	return rows
}

// padRight pads s with spaces to w cells.
func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
}
