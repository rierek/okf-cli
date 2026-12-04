// The glossary view: the register of the root as a tree, the detail of the node under the cursor
// beside it. The register is read in process through the core package (glossary.OpenAll); the
// view never runs an okf command. The tree is in glossary_tree.go; this file holds the state, the
// keys and the drawing.

package tui

import (
	"slices"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// glossaryView is the data and the cursor of screenGlossary.
type glossaryView struct {
	set    *glossary.Set
	root   *gnode
	holds  map[termKey][]*glossary.Record // the own collections that hold each term (see gtree)
	input  textinput.Model                // the query field of the view; the search screen keeps its own
	f      gFilter
	open   map[string]bool // keys of the open nodes
	rows   []grow          // the visible nodes, top down
	cursor int
	scroll int         // rows the detail pane is scrolled down
	layout glossLayout // how tree and cards share the body; v and V step through the ring
	ffield int         // the focused filter field: glossShowField or glossRegistersField
	field  string      // the focused card field (cardField.field) while the Details pane has the focus
	back   []glossBack // the views before each jump into a source project (O), newest last
}

// The fields of the glossary filter bar, in screen order.
const glossShowField, glossRegistersField = 0, 1

// registerLabels are the two choices of the Registers filter: own and referenced registers, or all.
var registerLabels = []string{"referenced", "all"}

// grow is one visible row of the tree.
type grow struct {
	n     *gnode
	depth int
}

// openGlossary reads the register of the root in process and shows the glossary view. A read error
// stays a toast and the screen stays.
func (m model) openGlossary() (tea.Model, tea.Cmd) {
	set, err := glossary.OpenAll(m.root)
	if err != nil {
		return m.showToast(toastError, "Glossary not read", err.Error(), true)
	}
	return m.showGlossary(set), nil
}

// showGlossary shows the glossary view on the set.
func (m model) showGlossary(set *glossary.Set) model {
	m.gloss.set = set
	if m.gloss.open == nil {
		m.gloss.open = map[string]bool{"root": true}
	}
	m = m.rebuildGlossary()
	m.screen = screenGlossary
	m.focus = focusList
	m.query.Blur()
	m.gloss.input.SetValue(m.gloss.f.query)
	m.gloss.input.Blur()
	return m
}

// newGlossaryInput is the query field of the glossary view.
func newGlossaryInput() textinput.Model {
	q := textinput.New()
	q.Prompt = "/ "
	q.Placeholder = "name, alias, summary, id or handle"
	q.PromptStyle = theme.Accent
	q.PlaceholderStyle = theme.Muted
	return q
}

// rebuildGlossary draws the tree again from the set and the filter; the cursor stays on its node
// when the node is still there.
func (m model) rebuildGlossary() model {
	g := m.gloss
	cur := g.cursorKey()
	t := buildTree(g.set, g.f)
	g.root, g.holds = t.root, t.holds
	g.rows = flatten(g.root, g.open)
	g.cursor = max(slices.IndexFunc(g.rows, func(r grow) bool { return r.n.key == cur }), 0)
	g.scroll = 0
	m.gloss = g
	return m
}

// reflowGlossary lists the visible rows again after a node opened or closed.
func (m model) reflowGlossary() model {
	g := m.gloss
	cur := g.cursorKey()
	g.rows = flatten(g.root, g.open)
	g.cursor = max(slices.IndexFunc(g.rows, func(r grow) bool { return r.n.key == cur }), 0)
	m.gloss = g
	return m
}

func (g glossaryView) cursorKey() string {
	if g.cursor < len(g.rows) {
		return g.rows[g.cursor].n.key
	}
	return ""
}

// flatten lists the nodes below n that show, depth first; a closed node hides what is below it.
func flatten(n *gnode, open map[string]bool) []grow {
	var rows []grow
	var walk func(n *gnode, depth int)
	walk = func(n *gnode, depth int) {
		rows = append(rows, grow{n, depth})
		if open[n.key] {
			for _, c := range n.children {
				walk(c, depth+1)
			}
		}
	}
	walk(n, 0)
	return rows
}

// focused is the node under the cursor, nil for an empty tree.
func (g glossaryView) focused() *gnode {
	if g.cursor < len(g.rows) {
		return g.rows[g.cursor].n
	}
	return nil
}

// keyGlossary handles the keys of the glossary view: the cursor, opening and closing nodes, the
// scroll of the detail pane; b or esc leaves.
func (m model) keyGlossary(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	g := m.gloss
	last := max(len(g.rows)-1, 0)
	switch {
	case keybind.Matches(msg, keys.BufferBack):
		return m.jumpBack()
	case keybind.Matches(msg, keys.GlossaryJump):
		return m.jumpToSource()
	case keybind.Matches(msg, keys.Up):
		g.cursor = max(g.cursor-1, 0)
	case keybind.Matches(msg, keys.Down):
		g.cursor = min(g.cursor+1, last)
	case keybind.Matches(msg, keys.Top):
		g.cursor = 0
	case keybind.Matches(msg, keys.Bottom):
		g.cursor = last
	case keybind.Matches(msg, keys.NodeToggle):
		if n := g.focused(); n != nil && len(n.children) > 0 {
			g.open[n.key] = !g.open[n.key]
			m.gloss = g
			return m.reflowGlossary(), nil
		}
	case keybind.Matches(msg, keys.NodeOpen):
		if n := g.focused(); n != nil && len(n.children) > 0 && !g.open[n.key] {
			g.open[n.key] = true
			m.gloss = g
			return m.reflowGlossary(), nil
		}
	case keybind.Matches(msg, keys.NodeClose):
		if n := g.focused(); n != nil && g.open[n.key] {
			g.open[n.key] = false
			m.gloss = g
			return m.reflowGlossary(), nil
		}
		g.cursor = g.parentRow()
	case keybind.Matches(msg, keys.GlossaryRename):
		return m.openRenameDialog()
	case keybind.Matches(msg, keys.GlossaryRemove):
		return m.openRemoveDialog()
	case keybind.Matches(msg, keys.GlossaryMarker):
		return m.addMarker()
	case keybind.Matches(msg, keys.Layout):
		return m.stepLayout(msg.String() == "V"), nil
	default:
		if next, cmd, ok := m.keyCard(msg); ok {
			return next, cmd
		}
		cw, ch := m.glossaryDetailSize()
		if next, ok := scrollKey(msg, g.scroll, len(m.glossaryCards(cw, ch)), ch); ok {
			g.scroll = next
			m.gloss = g
		}
		return m, nil
	}
	g.scroll = 0
	m.gloss = g
	return m, nil
}

// parentRow is the row of the parent of the row under the cursor; the root is its own parent.
func (g glossaryView) parentRow() int {
	if g.cursor >= len(g.rows) {
		return 0
	}
	depth := g.rows[g.cursor].depth
	for i := g.cursor - 1; i >= 0; i-- {
		if g.rows[i].depth < depth {
			return i
		}
	}
	return g.cursor
}

// keyGlossaryQuery handles a key while the query field of the glossary view has the focus: enter
// applies the text as the query of the tree, esc drops text that was never applied, tab and
// shift+tab step the focus ring; every other key goes to the field.
func (m model) keyGlossaryQuery(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keybind.Matches(msg, keys.Run):
		m.gloss.f.query = strings.TrimSpace(m.gloss.input.Value())
		m = m.rebuildGlossary()
		return m.setFocus(focusList)
	case keybind.Matches(msg, keys.Back):
		m.gloss.input.SetValue(m.gloss.f.query)
		return m.setFocus(focusList)
	case keybind.Matches(msg, keys.FocusIn):
		return m.stepFocus(1)
	case keybind.Matches(msg, keys.FocusOut):
		return m.stepFocus(-1)
	}
	var cmd tea.Cmd
	m.gloss.input, cmd = m.gloss.input.Update(msg)
	return m, cmd
}

// keyGlossaryFilter handles a key while the filter bar of the glossary view has the focus: left and
// right move between Show and Registers (Registers only under Show All), enter opens the value menu
// of the field, esc gives the focus back to the tree.
func (m model) keyGlossaryFilter(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keybind.Matches(msg, keys.Back):
		return m.setFocus(focusList)
	case keybind.Matches(msg, keys.FieldPrev):
		m.gloss.ffield = glossShowField
	case keybind.Matches(msg, keys.FieldNext):
		if m.gloss.f.show == showAll {
			m.gloss.ffield = glossRegistersField
		}
	case keybind.Matches(msg, keys.Open) && m.gloss.ffield == glossShowField:
		return m.openValueMenu("Show", showLabels[:], showLabels[m.gloss.f.show], applyHint, func(m model, c string) (tea.Model, tea.Cmd) {
			m.gloss.f.show = showFilter(slices.Index(showLabels[:], c))
			return m.rebuildGlossary(), nil
		}), nil
	case keybind.Matches(msg, keys.Open):
		return m.openValueMenu("Registers", registerLabels, registerLabels[boolIndex(m.gloss.f.allRegisters)], applyHint, func(m model, c string) (tea.Model, tea.Cmd) {
			m.gloss.f.allRegisters = c == registerLabels[1]
			return m.rebuildGlossary(), nil
		}), nil
	}
	return m, nil
}

// applyHint is the hint of a value menu that applies its choice as a filter.
const applyHint = "enter: apply   esc: cancel"

// boolIndex is 1 for true, 0 for false.
func boolIndex(b bool) int {
	if b {
		return 1
	}
	return 0
}

// keyGlossaryDetail handles a key while a card field of the Details pane has the focus: the arrows
// move between the fields in the order of the cards (no wrap), enter opens the field as its card key
// does, esc gives the focus back to the tree, space does nothing. ok is false for every other key,
// which then acts as in the tree (the card keys among them).
func (m model) keyGlossaryDetail(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	n := m.gloss.focused()
	grid := m.detailGrid(n)
	if len(grid) == 0 || keybind.Matches(msg, keys.Back) {
		next, cmd := m.setFocus(focusList)
		return next, cmd, true
	}
	r, c := 0, 0
	for i, row := range grid {
		if j := slices.Index(row, m.gloss.field); j >= 0 {
			r, c = i, j
		}
	}
	switch {
	case keybind.Matches(msg, keys.Up):
		r = max(r-1, 0)
	case keybind.Matches(msg, keys.Down):
		r = min(r+1, len(grid)-1)
	case keybind.Matches(msg, keys.FieldPrev):
		c = max(c-1, 0)
	case keybind.Matches(msg, keys.FieldNext):
		c++
	case keybind.Matches(msg, keys.CardEdit):
		for _, f := range cardFields() {
			if f.field == m.gloss.field {
				next, cmd := m.editField(n, f)
				return next, cmd, true
			}
		}
		return m, nil, true
	case keybind.Matches(msg, keys.NodeToggle):
		return m, nil, true
	default:
		return m, nil, false
	}
	m.gloss.field = grid[r][min(c, len(grid[r])-1)]
	return m.revealField(), nil, true
}

// fixDetailFocus keeps the focus of the Details pane on a field the node under the cursor has: the
// first one when the focused field is gone (an approved term has no Status field), the tree when
// the node has none.
func (m model) fixDetailFocus() model {
	if m.focus != focusDetail {
		return m
	}
	fields := m.detailFields()
	if slices.Contains(fields, m.gloss.field) {
		return m
	}
	if len(fields) == 0 {
		next, _ := m.setFocus(focusList)
		return next.(model)
	}
	m.gloss.field = fields[0]
	return m
}

// glossaryFooter are the key hints of the glossary view, chosen by the focus. In the list the shared
// keys come in the order of the search footer. The card keys (s n c d i x p o u), NodeClose,
// GlossaryRemove and GlossaryMarker stay out of it: the cards and the help overlay list them.
func (m model) glossaryFooter() []keybind.Binding {
	switch m.focus {
	case focusQuery:
		return []keybind.Binding{keys.Run, keys.Back}
	case focusFilter:
		f := m.gloss.f
		return pick([]binding{{keys.FieldNext, true}, {keys.Open, true}, {keys.FilterClear, f.show != showAll || f.allRegisters}, {keys.Back, true}})
	case focusDetail:
		return []keybind.Binding{keys.CardEdit, keys.FocusIn, keys.Back}
	}
	n := m.gloss.focused()
	_, _, jump := m.jumpTarget(n)
	f := m.gloss.f
	return pick([]binding{
		{toastDismissHint, m.escDismissesToast()},
		{keys.Down, len(m.gloss.rows) > 0},
		{keys.Layout, true},
		{keys.NodeToggle, n != nil && len(n.children) > 0},
		{keys.GlossaryJump, jump},
		{keys.GlossaryRename, m.renamable(n)},
		{keys.FocusIn, len(m.focusStops()) > 1},
		{keys.FocusOut, len(m.focusStops()) > 1},
		{keys.Search, true},
		{keys.Filter, true},
		{keys.FilterClear, f.show != showAll || f.allRegisters},
		{keys.BufferBack, true},
	})
}

// glossaryFilterBar is the filter bar of the view: the choice of terms and the reach of the search.
// A value off its default is peach (SRC-24); Registers acts only under Show All, so it is muted and
// without menu arrow under any other choice.
func (m model) glossaryFilterBar(width int) string {
	f := m.gloss.f
	tone := func(set bool, s string) string {
		if set {
			return peachText().Render(s)
		}
		return theme.Muted.Render(s)
	}
	focused, inert := -1, -1
	if m.focus == focusFilter {
		focused = m.gloss.ffield
	}
	if f.show != showAll {
		inert = glossRegistersField
	}
	return gridRow([]gridCell{
		{label: "Show", value: tone(f.show != showAll, showLabels[f.show])},
		{label: "Registers", value: tone(f.show == showAll && f.allRegisters, registerLabels[boolIndex(f.allRegisters)])},
	}, int(filterFieldCount), width, focused, inert)
}

// viewGlossary is the glossary screen: header, query field, filter bar, tree and detail pane,
// footer, in the outer frame of w×h cells.
func (m model) viewGlossary(w, h int) string {
	innerW := w - 2
	head, foot, avail := m.chrome(w, h)
	div := theme.Dim.Render(strings.Repeat("─", innerW))
	lw, dw := m.gloss.layout.widths(innerW)
	innerH := max(avail-2, 1)
	body := m.glossaryDetail(dw, innerH)
	if lw > 0 {
		body = lipgloss.JoinHorizontal(lipgloss.Top, m.glossaryTree(lw, innerH), body)
	}
	content := head + "\n" + div + "\n" + m.queryBox(innerW) + "\n" + m.glossaryFilterBar(innerW) + "\n" + body + "\n" + div + "\n" + foot
	return outerBorder(content, innerW)
}

// glossaryDetailSize is the area of the cards inside the Details pane, as viewGlossary splits the
// screen in the active glossary layout: the pane's outer width less its border, the inner height of
// the panes.
func (m model) glossaryDetailSize() (cardsW, cardsH int) {
	w, h := m.size()
	_, _, avail := m.chrome(w, h)
	_, dw := m.gloss.layout.widths(w - 2)
	return dw - 2, max(avail-2, 1)
}

// glossaryTree is the tree pane: one row per visible node, indented by depth.
func (m model) glossaryTree(outerW, innerH int) string {
	g := m.gloss
	rowW := max(outerW-6, 1) // border, the cursor mark, and the margin renderPane keeps
	rows := make([]string, len(g.rows))
	for i, r := range g.rows {
		rows[i] = m.treeRow(r, rowW)
	}
	start := windowStart(len(rows), innerH, g.cursor)
	title := "Glossary"
	if g.set != nil && g.set.Own.Scope != "" {
		title += " · " + g.set.Own.Scope // after a jump the title names the project
	}
	return renderPane(pane{rows: windowAround(rows, innerH, g.cursor), cursor: g.cursor - start, isList: true}, title, outerW-2, innerH, m.focus == focusList)
}

// treeRow is one row: the indent, "+" or "-" for a node with children, and the label; a term that
// belongs to its collection only by inherited membership stands after "↳ ". The kind of the node is
// the badge of the detail pane, not text in the row.
func (m model) treeRow(r grow, w int) string {
	n := r.n
	mark := "  "
	if len(n.children) > 0 {
		mark = "+ "
		if m.gloss.open[n.key] {
			mark = "- "
		}
	}
	label := n.label
	if n.kind == nodeRoot || n.kind == nodeHierarchy {
		label = theme.Header.Render(label)
	} else if n.kind == nodeNote {
		label = theme.Muted.Render(label)
	}
	if n.inherited {
		mark += "↳ "
	}
	return truncate(strings.Repeat("  ", r.depth)+mark+label, w)
}

// glossaryDetail is the Details pane of the node under the cursor: its cards, scrolled by the user,
// framed outerW cells wide and innerH+2 lines high (the height of the tree pane with its border). The
// title names why the node cannot be edited here, if it cannot.
func (m model) glossaryDetail(outerW, innerH int) string {
	w := outerW - 2
	lines := m.glossaryCards(w, innerH)
	lines = lines[min(m.gloss.scroll, max(len(lines)-innerH, 0)):]
	lines = lines[:min(len(lines), innerH)]
	blank := strings.Repeat(" ", w)
	for len(lines) < innerH {
		lines = append(lines, blank)
	}
	title := "Details"
	if reason := m.lockReason(m.gloss.focused()); reason != "" {
		title += valueSep + reason
	}
	col := theme.Overlay
	if m.focus == focusDetail {
		col = theme.Mauve
	}
	return titledBox(lines, title, w, col)
}

// scopesOf are the scopes of registers.
func scopesOf(regs []*glossary.Register) []string {
	out := make([]string, len(regs))
	for i, r := range regs {
		out[i] = r.Scope
	}
	return out
}

// inheritedText says that the term under the cursor is a member of its collection through a
// parent, and names the member it stands under: the nearest ancestor row that is no inherited term.
func (g glossaryView) inheritedText() string {
	want := g.rows[g.cursor].depth - 1
	for i := g.cursor - 1; i >= 0 && want >= 0; i-- {
		if r := g.rows[i]; r.depth == want {
			if r.n.kind == nodeTerm && !r.n.inherited {
				return "inherited via " + r.n.label
			}
			want--
		}
	}
	return "inherited (descendant of a member)"
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// parentNames are the names of the own parents of an own term; a parent that is a term reference
// shows as the term it points at, with its project.
func (m model) parentNames(rec *glossary.Record) []string {
	set := m.gloss.set
	var out []string
	for _, id := range rec.Parents {
		for _, p := range set.Own.ByID(id) {
			switch p.Kind {
			case glossary.KindTerm:
				out = append(out, p.Name)
			case glossary.KindTermRef:
				if t, reg, _ := set.TermOrigin(p); t != nil {
					out = append(out, t.Name+" ["+reg.Scope+"]")
				}
			}
		}
	}
	return out
}

// ownChildren are the names of the own terms that stand below an own term reference to the term
// (any of refs): the children of a foreign term, as the own register has them.
func (m model) ownChildren(refs []*glossary.Record) []string {
	var out []string
	for i := range m.gloss.set.Own.Records {
		rec := &m.gloss.set.Own.Records[i]
		if rec.Kind == glossary.KindTerm && slices.ContainsFunc(refs, func(ref *glossary.Record) bool { return slices.Contains(rec.Parents, ref.ID) }) {
			out = append(out, rec.Name)
		}
	}
	return out
}
