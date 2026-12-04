// The write dialogs of the glossary view: rename, remove and the buffer entries of the tree. They
// are an adapter on the core: the plan comes from (*Set).PlanRename and (*Set).PlanRemove, the write
// is the plan's Apply, the same ones `okf glossary rename` and `okf glossary remove` run. The dialog
// adds no rule of its own: what the core refuses it shows, what the core plans it lists before the
// author confirms. The buffer entries put the empty marker pair of a collection, or the pointer of a
// term, into the session buffer and offer no document: the author places the pair, `okf glossary
// update` fills the block.

package tui

import (
	"fmt"
	"slices"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// dialogStage is where a glossary dialog stands.
type dialogStage int

const (
	stageName    dialogStage = iota // rename: the new name is typed
	stageReview                     // the plan stands, nothing is written yet
	stageRefused                    // the core refused: the reasons are shown, nothing is written
)

// glossaryDialog is the state of overlayGlossary. rename or remove holds the plan of the stage
// review; rows are what the box shows of the plan, scrolled by the user.
type glossaryDialog struct {
	remove bool // remove dialog, else rename
	stage  dialogStage
	title  string
	query  string // the entry, as the lookup of the core takes it
	shown  string // the entry as the author knows it: `handle#id`
	input  textinput.Model
	rename *glossary.RenamePlan
	rmPlan *glossary.RemovePlan
	rows   []string
	scroll int
}

// entryPointer is `handle#id` of an entry of the own register.
func (m model) entryPointer(n *gnode) string { return m.gloss.set.Own.HandleOf(n.rec) + "#" + n.rec.ID }

// entryQuery is the pointer `scope#id` of the entry of node n: the ID decides, so a name that
// several entries hold cannot make the lookup ambiguous.
func entryQuery(n *gnode) string { return n.reg.Scope + "#" + n.rec.ID }

// renamable is the node of a term or collection of the own register: what `rename` acts on. The
// core still decides; this only keeps the keys off entries it can never take.
func (m model) renamable(n *gnode) bool {
	return n != nil && n.rec != nil && n.reg == m.gloss.set.Own && (n.rec.Kind == glossary.KindTerm || n.rec.Kind == glossary.KindCollection)
}

// removable is the node of an entry of the own register.
func (m model) removable(n *gnode) bool {
	return n != nil && n.rec != nil && n.reg == m.gloss.set.Own
}

// entryNode is the node under the cursor when ok accepts it; otherwise it says so in a toast.
func (m model) entryNode(verb, what string, ok func(*gnode) bool) (*gnode, tea.Model, tea.Cmd) {
	if n := m.gloss.focused(); ok(n) {
		return n, nil, nil
	}
	next, cmd := m.showToast(toastWarn, verb+": nothing to act on", "Put the cursor on "+what+" of this project.", false)
	return nil, next, cmd
}

// openRenameDialog is the rename key: it asks for the new name of the entry under the cursor.
func (m model) openRenameDialog() (tea.Model, tea.Cmd) {
	n, next, cmd := m.entryNode("Rename", "a term or a collection", m.renamable)
	if n == nil {
		return next, cmd
	}
	in := textinput.New()
	in.Prompt = ""
	in.Width = m.nameWidth()
	in.SetValue(n.rec.Name)
	in.CursorEnd()
	cmd = in.Focus()
	m.overlay = overlayGlossary
	m.gdlg = glossaryDialog{title: fmt.Sprintf("Rename %s %s", n.rec.Kind, n.rec.Name), query: entryQuery(n), shown: m.entryPointer(n), input: in}
	return m, cmd
}

// openRemoveDialog is the remove key: it asks the core for the plan right away and shows either
// the confirmation or every reason the core refuses with.
func (m model) openRemoveDialog() (tea.Model, tea.Cmd) {
	n, next, cmd := m.entryNode("Remove", "an entry", m.removable)
	if n == nil {
		return next, cmd
	}
	plan, err := glossary.PlanRemoveAt(m.root, entryQuery(n))
	if err != nil {
		return m.showToast(toastError, "Remove failed", err.Error(), true)
	}
	d := glossaryDialog{remove: true, title: fmt.Sprintf("Remove %s %s", n.rec.Kind, n.rec.Name), query: entryQuery(n), rmPlan: plan, stage: stageReview}
	d.rows = removeRows(plan)
	if plan.Refused() {
		d.stage = stageRefused
	}
	m.overlay, m.gdlg = overlayGlossary, d
	return m, nil
}

// refusalRows are the reasons of a refused plan, one row per line of its refusal text.
func refusalRows(text string) []string {
	rows := []string{"Nothing is written."}
	for _, line := range strings.Split(text, "\n") {
		rows = append(rows, "- "+line)
	}
	return rows
}

// removeRows are the lines of a remove plan: the refusals, one per place; or what removing writes;
// then the notes and what was not checked.
func removeRows(plan *glossary.RemovePlan) []string {
	var rows []string
	if plan.Refused() {
		rows = refusalRows(plan.Plan.RefusalText())
	} else {
		rows = append(rows, plan.Target()+" is used nowhere.",
			"The register keeps the tombstone "+plan.Changes[0].Entry.JSON()+"; the ID is never given out again.")
		for _, w := range plan.Warnings() {
			rows = append(rows, "Warning: "+w)
		}
	}
	if plan.Report != nil {
		for _, note := range plan.Report.Notes {
			rows = append(rows, "Note: "+note)
		}
		if len(plan.Report.NotChecked) > 0 {
			rows = append(rows, "Not checked: "+strings.Join(plan.Report.NotChecked, "; "))
		}
	}
	return rows
}

// planRename asks the core for the rename on the register as it stands on disk now, and moves the
// dialog to the review of the plan or to the reasons of the refusal.
func (m model) planRename() (tea.Model, tea.Cmd) {
	d := m.gdlg
	plan, _, err := glossary.PlanRenameAt(m.root, d.query, d.input.Value())
	if err != nil {
		return m.closeGlossaryDialog().showToast(toastError, "Rename failed", err.Error(), true)
	}
	d.rename, d.scroll = plan, 0
	d.rows = renameRows(plan)
	d.stage = stageReview
	if plan.Refused() {
		d.stage = stageRefused
	}
	m.gdlg = d
	m.gdlg.input.Blur()
	return m, nil
}

// renameRows are the lines of a rename plan: the refusals, or the handles and the files the rename
// rewrites.
func renameRows(plan *glossary.RenamePlan) []string {
	if plan.Refused() {
		return refusalRows(plan.RefusalText())
	}
	rows := []string{
		"New handle  " + plan.NewHandle + "#" + plan.ID,
		"Old handle  " + plan.OldHandle + "#" + plan.ID,
		"",
		"Rewrites:",
		fmt.Sprintf("  %s  (%d %s)", plan.File, len(plan.Changes), plural(len(plan.Changes), "record", "records")),
	}
	for _, e := range plan.Files {
		rows = append(rows, "  "+e.Path)
	}
	for _, w := range plan.Warnings() {
		rows = append(rows, "", "Warning: "+w)
	}
	return rows
}

// closeGlossaryDialog drops the dialog.
func (m model) closeGlossaryDialog() model {
	m.overlay, m.gdlg = overlayNone, glossaryDialog{}
	return m
}

// keyGlossaryDialog handles input while a glossary dialog is open (full capture): the name field
// types; the review confirms or goes back; every stage scrolls its rows.
func (m model) keyGlossaryDialog(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	d := m.gdlg
	if d.stage == stageName {
		switch {
		case keybind.Matches(msg, keys.Back):
			return m.closeGlossaryDialog(), nil
		case keybind.Matches(msg, keys.Run):
			return m.planRename()
		}
		var cmd tea.Cmd
		d.input.Width = m.nameWidth()
		m.gdlg.input, cmd = d.input.Update(msg)
		return m, cmd
	}
	switch {
	case keybind.Matches(msg, keys.Up):
		m.gdlg.scroll = max(d.scroll-1, 0)
	case keybind.Matches(msg, keys.Down):
		m.gdlg.scroll = min(d.scroll+1, max(len(m.dialogLines())-m.dialogRows(), 0))
	case d.stage == stageReview && keybind.Matches(msg, keys.Confirm):
		return m.applyGlossaryDialog()
	case keybind.Matches(msg, keys.Cancel), d.stage == stageRefused && keybind.Matches(msg, keys.Confirm):
		if d.remove {
			return m.closeGlossaryDialog(), nil
		}
		m.gdlg = glossaryDialog{title: d.title, query: d.query, shown: d.shown, input: d.input} // back to the name
		return m, m.gdlg.input.Focus()
	}
	return m, nil
}

// applyGlossaryDialog writes the plan of the review with the plan's own Apply, then reads the
// register again so that the tree shows what is on disk.
func (m model) applyGlossaryDialog() (tea.Model, tea.Cmd) {
	d := m.gdlg
	var err error
	var done string
	if d.remove {
		err, done = d.rmPlan.Apply(m.root), "Removed "+d.rmPlan.Target()
	} else {
		err, done = d.rename.Apply(m.root), fmt.Sprintf("Renamed %s to %s", d.rename.OldHandle, d.rename.NewHandle)
	}
	m = m.closeGlossaryDialog()
	set, readErr := glossary.OpenAll(m.root) // after a write and after a drift alike, the tree shows the disk
	if readErr == nil {
		m = m.reloadGlossary(set)
	}
	switch {
	case err != nil:
		return m.showToast(toastError, "Nothing written", err.Error(), true)
	case readErr != nil:
		return m.showToast(toastError, "Written, glossary not read again", readErr.Error(), true)
	}
	return m.showToast(toastInfo, done, "", false)
}

// reloadGlossary shows the tree of set; the cursor stays on its node. When the node is gone (its
// key holds the path, so a parent or membership change moves it), the cursor goes to the first node
// of the same entry (register and ID), its branch opened, else to the row where the node was.
// A focused card field the node no longer has gives way (fixDetailFocus).
func (m model) reloadGlossary(set *glossary.Set) model {
	was, key, old := m.gloss.cursor, m.gloss.cursorKey(), m.gloss.focused()
	m.gloss.set = set
	m = m.rebuildGlossary()
	if m.gloss.cursorKey() != key {
		m.gloss.cursor = min(was, max(len(m.gloss.rows)-1, 0))
		if old != nil && old.rec != nil && old.reg != nil {
			m = m.landOn(old.reg.Scope, old.rec.ID)
		}
	}
	return m.fixDetailFocus()
}

// landOn puts the cursor on the first node of the entry with the register scope and the ID, its
// branch opened; the cursor stays when the tree has no such node.
func (m model) landOn(scope, id string) model {
	path := entryPath(m.gloss.root, scope, id)
	if path == nil {
		return m
	}
	for _, n := range path[:len(path)-1] {
		m.gloss.open[n.key] = true
	}
	m = m.reflowGlossary()
	if i := slices.IndexFunc(m.gloss.rows, func(r grow) bool { return r.n == path[len(path)-1] }); i >= 0 {
		m.gloss.cursor = i
	}
	return m
}

// entryPath is the path from n to the first node (depth first) of the entry with the register scope
// and the ID; nil when the tree has none.
func entryPath(n *gnode, scope, id string) []*gnode {
	if n.rec != nil && n.reg != nil && n.rec.ID == id && n.reg.Scope == scope {
		return []*gnode{n}
	}
	for _, c := range n.children {
		if p := entryPath(c, scope, id); p != nil {
			return append([]*gnode{n}, p...)
		}
	}
	return nil
}

// glossaryBufferToggle is the space key of the tree: a collection or collection reference puts its
// empty marker pair into the buffer, a term puts its pointer; a second press takes the entry out
// again. The entries have no file; the export is the pair, respectively the pointer. Any other node
// ignores the key.
func (m model) glossaryBufferToggle() (tea.Model, tea.Cmd) {
	n := m.gloss.focused()
	if n == nil || n.rec == nil {
		return m, nil
	}
	var e bufferEntry
	var ptr string
	switch n.kind {
	case nodeCollection, nodeColRef:
		ptr = m.gloss.set.Own.HandleOf(n.rec)
		e = bufferEntry{
			id: "glossary-marker:" + ptr, Title: n.rec.Name, Type: "glossary block marker",
			Description: "Place both marker lines in a Markdown document, then run `okf glossary update`: it fills the block.",
			Export:      glossary.MarkerPair(ptr),
		}
	case nodeTerm:
		ptr = n.reg.HandleOf(n.rec) + "#" + n.rec.ID
		e = bufferEntry{
			id: "glossary-term:" + ptr, Title: n.rec.Name, Type: "glossary term",
			Description: n.rec.Summary, Export: "`" + ptr + "`\n",
		}
	default:
		return m, nil
	}
	added := !m.buf.has(e.id)
	m.buf = m.buf.toggle(e)
	if added {
		return m.showToast(toastInfo, "Added to the buffer", ptr, false)
	}
	return m.showToast(toastInfo, "Removed from the buffer", ptr, false)
}

// dialogLines are the rows of the dialog wrapped to the box.
func (m model) dialogLines() []string {
	var lines []string
	for _, r := range m.gdlg.rows {
		indent := ""
		if strings.HasPrefix(r, "- ") { // a wrapped place hangs under its text
			indent = "  "
		}
		for i, l := range strings.Split(wrapText(r, m.stableWidth()-4-len(indent)), "\n") {
			if i > 0 {
				l = indent + l
			}
			lines = append(lines, l)
		}
	}
	return lines
}

// dialogRows is the number of rows of text the box shows at once: the body of the stable box, less
// the scroll line when the text is longer than the body.
func (m model) dialogRows() int {
	if len(m.dialogLines()) > m.stableRows() {
		return m.stableRows() - 1
	}
	return m.stableRows()
}

const nameLabel = "New name: "

// nameWidth is the width of the name field: the box less its label and the cursor. The field needs
// it while it is edited, not only when it is drawn: only then does the end of a long name scroll
// into view.
func (m model) nameWidth() int { return m.stableWidth() - 2 - len(nameLabel) - 1 }

// glossaryDialogBox is the glossary dialog.
func (m model) glossaryDialogBox() string {
	d := m.gdlg
	hint := func(key, what string) string { return theme.Accent.Render(key) + theme.Dim.Render(": "+what+"   ") }
	if d.stage == stageName {
		in := d.input
		in.Width = m.nameWidth()
		body := theme.Dim.Render(d.shown) + "\n" + theme.Dim.Render(nameLabel) + in.View()
		return m.stableBox(d.title, body, hint("enter", "show the plan")+hint("esc", "cancel"), theme.Mauve)
	}
	lines := m.dialogLines()
	rows := m.dialogRows()
	start := min(d.scroll, max(len(lines)-rows, 0))
	shown := lines[start:min(start+rows, len(lines))]
	body := strings.Join(shown, "\n")
	if len(lines) > m.stableRows() {
		body += "\n" + theme.Muted.Render(fmt.Sprintf("↑/↓ rows %d-%d of %d", start+1, start+len(shown), len(lines)))
	}
	border := theme.Mauve
	if d.remove {
		border = theme.Red
	}
	var footer string
	switch {
	case d.stage == stageRefused && d.remove:
		footer = hint("esc", "close")
	case d.stage == stageRefused:
		footer = hint("esc", "change the name")
	case d.remove:
		footer = hint("enter/y", "remove") + hint("esc/n", "cancel")
	default:
		footer = hint("enter/y", "rename") + hint("esc/n", "change the name")
	}
	title := d.title
	if d.stage == stageRefused {
		title += ": refused"
		border = theme.Red
	}
	return m.stableBox(title, body, footer, border)
}

// pressInGlossary presses b in the glossary view, the only place where the key acts; the field of
// the view gives up the focus first, the way the command center left it.
func (m model) pressInGlossary(name string, b keybind.Binding) (tea.Model, tea.Cmd) {
	if m.screen != screenGlossary {
		return m.showToast(toastWarn, name, "Works in the glossary view, open it with view: glossary.", false)
	}
	next, _ := m.setFocus(focusList)
	return next.(model).press(b)
}
