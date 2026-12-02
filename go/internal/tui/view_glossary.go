// The glossary view: the register of the root as a tree, the detail of the node under the cursor
// beside it. The register is read in process through the core package (glossary.OpenAll); the
// view never runs an okf command. The tree is in glossary_tree.go; this file holds the state, the
// keys and the drawing.

package tui

import (
	"fmt"
	"slices"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// glossaryView is the data and the cursor of screenGlossary.
type glossaryView struct {
	set    *glossary.Set
	root   *gnode
	f      gFilter
	open   map[string]bool // keys of the open nodes
	rows   []grow          // the visible nodes, top down
	cursor int
	scroll int // rows the detail pane is scrolled down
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
	m.query.SetValue(m.gloss.f.query)
	m.query.Blur()
	return m
}

// rebuildGlossary draws the tree again from the set and the filter; the cursor stays on its node
// when the node is still there.
func (m model) rebuildGlossary() model {
	g := m.gloss
	cur := g.cursorKey()
	g.root = buildTree(g.set, g.f)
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
		m.screen = screenSearch
		return m, nil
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
	default:
		_, dw, innerH := m.geometry()
		if next, ok := scrollKey(msg, g.scroll, len(m.glossaryDetailRows(max(dw-4, 1))), innerH); ok {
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

// applyGlossaryQuery makes the text of the query field the query of the tree (enter in the field).
func (m model) applyGlossaryQuery() (tea.Model, tea.Cmd) {
	m.gloss.f.query = strings.TrimSpace(m.query.Value())
	m = m.rebuildGlossary()
	return m.setFocus(focusList)
}

// glossaryFooter are the key hints of the glossary view.
func (m model) glossaryFooter() []keybind.Binding {
	n := m.gloss.focused()
	return pick([]binding{
		{toastDismissHint, m.escDismissesToast()},
		{keys.Run, m.inInput()},
		{keys.Back, m.inInput()},
		{keys.Down, !m.inInput() && len(m.gloss.rows) > 0},
		{keys.NodeToggle, !m.inInput() && n != nil && len(n.children) > 0},
		{keys.NodeClose, !m.inInput()},
		{keys.GlossaryShow, !m.inInput()},
		{keys.GlossaryAll, !m.inInput()},
		{keys.Search, !m.inInput()},
		{keys.BufferBack, !m.inInput()},
	})
}

// glossaryFilterBar is the filter bar of the view: the choice of terms and the reach of the search.
func (m model) glossaryFilterBar(width int) string {
	registers := "referenced"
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
	lw, dw := splitWidths(innerW)
	innerH := max(avail-2, 1)
	body := lipgloss.JoinHorizontal(lipgloss.Top, m.glossaryTree(lw, innerH), m.glossaryDetail(dw, innerH))
	content := head + "\n" + div + "\n" + m.queryBox(innerW) + "\n" + m.glossaryFilterBar(innerW) + "\n" + body + "\n" + div + "\n" + foot
	return outerBorder(content, innerW)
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

// treeRow is one row: the indent, "+" or "-" for a node with children, the label and the tags that
// tell what the node is.
func (m model) treeRow(r grow, w int) string {
	n := r.n
	mark := "  "
	if len(n.children) > 0 {
		mark = "+ "
		if m.gloss.open[n.key] {
			mark = "- "
		}
	}
	label, tags := n.label, n.tags()
	if n.kind == nodeRoot || n.kind == nodeHierarchy {
		label = theme.Header.Render(label)
	} else if n.kind == nodeNote || n.inherited {
		label = theme.Muted.Render(label)
	}
	return truncate(strings.Repeat("  ", r.depth)+mark+label+theme.Muted.Render(tags), w)
}

// tags are the dimmed words behind a label.
func (n *gnode) tags() string {
	var tags []string
	switch n.kind {
	case nodeRoot:
		tags = append(tags, "own project")
	case nodeCollection:
		tags = append(tags, fmt.Sprintf("collection · %d", n.count))
	case nodeColRef:
		tags = append(tags, fmt.Sprintf("reference · %d", n.count))
	case nodeTerm:
		switch {
		case n.reg != nil && n.origin != "":
			foreign := "[" + n.reg.Scope + "] " + n.origin
			if n.ref != nil {
				foreign = "[" + n.reg.Scope + "] reference"
			}
			tags = append(tags, foreign)
		case n.rec != nil && n.rec.Status == glossary.StatusDraft:
			tags = append(tags, "draft")
		}
		if n.inherited {
			tags = append(tags, "inherited")
		}
	}
	if len(tags) == 0 {
		return ""
	}
	return "  " + strings.Join(tags, " · ")
}

// glossaryDetail is the detail pane of the node under the cursor, scrolled by the user.
func (m model) glossaryDetail(outerW, innerH int) string {
	return previewPane(m.glossaryDetailRows(max(outerW-4, 1)), m.gloss.scroll, outerW, innerH)
}

// glossaryDetailRows are the rows of the detail pane at text width w.
func (m model) glossaryDetailRows(w int) []string {
	g := m.gloss
	n := g.focused()
	if n == nil {
		return []string{theme.Muted.Render("(nothing selected)")}
	}
	var rows []string
	field := func(label, value string) { rows = append(rows, detailField(label, value, w)...) }
	rows = append(rows, theme.Header.Render(truncate(n.label, w)))
	switch n.kind {
	case nodeRoot:
		own := g.set.Own
		field("project", own.Scope)
		field("register", orDash(own.File))
		field("terms", fmt.Sprint(own.Count(glossary.KindTerm)))
		field("collections", fmt.Sprint(own.Count(glossary.KindCollection)))
		field("references", fmt.Sprintf("%d term, %d collection", own.Count(glossary.KindTermRef), own.Count(glossary.KindColRef)))
		field("registers", orDash(strings.Join(scopesOf(g.set.Others), ", ")))
		for _, note := range append(slices.Clone(own.Notes), g.set.Notes...) {
			field("note", note)
		}
	case nodeHierarchy:
		field("terms", "every term of the register by its parents, term references included")
	case nodeCollection:
		rows = append(rows, m.collectionRows(n, w)...)
	case nodeColRef:
		scope, _, _ := strings.Cut(n.rec.Target, ".")
		field("origin", "referenced · project "+scope)
		field("write lock", "read-only: the collection belongs to project "+scope+", change it there")
		field("handle", g.set.Own.HandleOf(n.rec)+"#"+n.rec.ID)
		field("target", orDash(n.rec.Target))
		field("terms", fmt.Sprint(n.count))
	case nodeTerm:
		rows = append(rows, m.termRows(n, w)...)
	case nodeNote:
		field("note", n.label)
	}
	return rows
}

// scopesOf are the scopes of registers.
func scopesOf(regs []*glossary.Register) []string {
	out := make([]string, len(regs))
	for i, r := range regs {
		out[i] = r.Scope
	}
	return out
}

// collectionRows are the detail rows of an own collection.
func (m model) collectionRows(n *gnode, w int) []string {
	own := m.gloss.set.Own
	var members []string
	for _, id := range n.rec.Members {
		if shown, ok := own.Pointer(id); ok {
			members = append(members, shown)
		}
	}
	field := func(label, value string) []string { return detailField(label, value, w) }
	var rows []string
	for _, f := range [][2]string{
		{"handle", own.HandleOf(n.rec) + "#" + n.rec.ID},
		{"form", orDash(n.rec.Form)},
		{"summary", orDash(n.rec.Summary)},
		{"description", orDash(n.rec.Description)},
		{"terms", fmt.Sprint(n.count)},
		{"members", orDash(strings.Join(members, ", "))},
	} {
		rows = append(rows, field(f[0], f[1])...)
	}
	return rows
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// termRows are the detail rows of a term: for a term of another register its origin and the write
// lock, then the entry, the own parents and the collections that hold it, each apart.
func (m model) termRows(n *gnode, w int) []string {
	set := m.gloss.set
	rec, reg := n.rec, n.reg
	var rows []string
	field := func(label, value string) { rows = append(rows, detailField(label, value, w)...) }
	if reg != set.Own {
		field("origin", n.origin+" · project "+reg.Scope)
		field("write lock", "read-only: the term belongs to project "+reg.Scope+", change it there")
		if n.ref != nil {
			field("reference", "term reference "+n.ref.ID+", reach "+orDash(n.ref.Reach))
		}
	} else {
		field("origin", "own")
	}
	field("handle", reg.HandleOf(rec)+"#"+rec.ID)
	field("status", orDash(rec.Status))
	field("summary", orDash(rec.Summary))
	field("description", orDash(rec.Description))
	aliases := make([]string, len(rec.Aliases))
	for i, a := range rec.Aliases {
		aliases[i] = a.Name
		if a.Lang != "" {
			aliases[i] += " (" + a.Lang + ")"
		}
	}
	field("aliases", orDash(strings.Join(aliases, ", ")))
	field("avoid", orDash(strings.Join(rec.Avoid, ", ")))
	if reg == set.Own {
		field("own parents", orDash(strings.Join(m.parentNames(rec), ", ")))
	} else {
		field("children", orDash(strings.Join(m.ownChildren(n.ref), ", ")))
	}
	var cols []string
	for _, c := range set.CollectionsOf(glossary.Hit{Record: rec, Register: reg}) {
		cols = append(cols, c.Name)
	}
	field("collections", orDash(strings.Join(cols, ", ")))
	return rows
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

// ownChildren are the names of the own terms that stand below an own term reference: the children
// of a foreign term, as the own register has them.
func (m model) ownChildren(ref *glossary.Record) []string {
	if ref == nil {
		return nil
	}
	var out []string
	for i := range m.gloss.set.Own.Records {
		if rec := &m.gloss.set.Own.Records[i]; rec.Kind == glossary.KindTerm && slices.Contains(rec.Parents, ref.ID) {
			out = append(out, rec.Name)
		}
	}
	return out
}
