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
}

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

// keyGlossary handles the keys of the glossary view: the cursor, opening and closing nodes, the two
// filters, the scroll of the detail pane; b or esc leaves.
func (m model) keyGlossary(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	g := m.gloss
	last := max(len(g.rows)-1, 0)
	switch {
	case keybind.Matches(msg, keys.BufferBack):
		return m.toSearch(), nil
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
	case keybind.Matches(msg, keys.GlossaryShow):
		g.f.show = (g.f.show + 1) % showFilterCount
		m.gloss = g
		return m.rebuildGlossary(), nil
	case keybind.Matches(msg, keys.GlossaryAll):
		g.f.allRegisters = !g.f.allRegisters
		m.gloss = g
		return m.rebuildGlossary(), nil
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
// shift+tab leave the field (there is no filter bar to step to); every other key goes to the field.
func (m model) keyGlossaryQuery(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keybind.Matches(msg, keys.Run):
		m.gloss.f.query = strings.TrimSpace(m.gloss.input.Value())
		m = m.rebuildGlossary()
		return m.setFocus(focusList)
	case keybind.Matches(msg, keys.Back):
		m.gloss.input.SetValue(m.gloss.f.query)
		return m.setFocus(focusList)
	case keybind.Matches(msg, keys.FocusIn), keybind.Matches(msg, keys.FocusOut):
		return m.setFocus(focusList)
	}
	var cmd tea.Cmd
	m.gloss.input, cmd = m.gloss.input.Update(msg)
	return m, cmd
}

// glossaryFooter are the key hints of the glossary view. The card keys (s n c d i x p o u) stay out
// of it: they stand in the card frames, and the help overlay lists them.
func (m model) glossaryFooter() []keybind.Binding {
	n := m.gloss.focused()
	return pick([]binding{
		{toastDismissHint, m.escDismissesToast()},
		{keys.Run, m.inInput()},
		{keys.Back, m.inInput()},
		{keys.Down, !m.inInput() && len(m.gloss.rows) > 0},
		{keys.NodeToggle, !m.inInput() && n != nil && len(n.children) > 0},
		{keys.NodeClose, !m.inInput() && n != nil && (m.gloss.open[n.key] || n.kind != nodeRoot)},
		{keys.GlossaryShow, !m.inInput()},
		{keys.GlossaryAll, !m.inInput()},
		{keys.GlossaryRename, !m.inInput() && m.renamable(n)},
		{keys.GlossaryRemove, !m.inInput() && m.removable(n)},
		{keys.GlossaryMarker, !m.inInput() && n != nil && (n.kind == nodeCollection || n.kind == nodeColRef)},
		{keys.Layout, !m.inInput()},
		{keys.Search, !m.inInput()},
		{keys.BufferBack, !m.inInput()},
	})
}

// glossaryFilterBar is the filter bar of the view: the choice of terms and the reach of the search.
func (m model) glossaryFilterBar(width int) string {
	registers := "own + referenced"
	if m.gloss.f.allRegisters {
		registers = "all registers"
	}
	return gridRow([]gridCell{
		{label: "Show", value: showLabels[m.gloss.f.show]},
		{label: "Registers", value: registers},
	}, width, -1)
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
	return renderPane(pane{rows: windowAround(rows, innerH, g.cursor), cursor: g.cursor - start, isList: true}, "Glossary", outerW-2, innerH, m.focus == focusList)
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
	return titledBox(lines, title, w, theme.Overlay)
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
