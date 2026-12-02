// The write dialogs of the glossary view: rename, remove and the marker entry. They are an adapter
// on the core: the plan comes from (*Set).PlanRename and (*Set).PlanRemove, the write is the
// plan's Apply, the same ones `okf glossary rename` and `okf glossary remove` run. The dialog adds
// no rule of its own: what the core refuses it shows, what the core plans it lists before the
// author confirms. The marker entry puts the empty marker pair into the session buffer and offers
// no document: the author places the pair, `okf glossary update` fills the block.

package tui

import (
	"fmt"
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
	input  textinput.Model
	rename *glossary.RenamePlan
	rmPlan *glossary.RemovePlan
	rows   []string
	scroll int
}

// entryQuery is the pointer `scope#id` of the entry of node n: the ID decides, so a name that
// several entries hold cannot make the lookup ambiguous.
func entryQuery(n *gnode) string { return n.reg.Scope + "#" + n.rec.ID }

// entryNode is the node under the cursor when it stands for an entry; otherwise it says so in a
// toast.
func (m model) entryNode(verb string) (*gnode, tea.Model, tea.Cmd) {
	if n := m.gloss.focused(); n != nil && n.rec != nil {
		return n, nil, nil
	}
	next, cmd := m.showToast(toastWarn, verb+": nothing to act on", "Put the cursor on a term or a collection.", false)
	return nil, next, cmd
}

// openRenameDialog is the rename key: it asks for the new name of the entry under the cursor.
func (m model) openRenameDialog() (tea.Model, tea.Cmd) {
	n, next, cmd := m.entryNode("Rename")
	if n == nil {
		return next, cmd
	}
	in := textinput.New()
	in.Prompt, in.CharLimit = "", 120
	in.SetValue(n.rec.Name)
	in.CursorEnd()
	cmd = in.Focus()
	m.overlay = overlayGlossary
	m.gdlg = glossaryDialog{title: fmt.Sprintf("Rename %s %s", n.rec.Kind, n.rec.Name), query: entryQuery(n), input: in}
	return m, cmd
}

// openRemoveDialog is the remove key: it asks the core for the plan right away and shows either
// the confirmation or every reason the core refuses with.
func (m model) openRemoveDialog() (tea.Model, tea.Cmd) {
	n, next, cmd := m.entryNode("Remove")
	if n == nil {
		return next, cmd
	}
	set, err := glossary.OpenHost(m.root)
	if err != nil {
		return m.showToast(toastError, "Glossary not read", err.Error(), true)
	}
	plan, err := set.PlanRemove(m.root, entryQuery(n))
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

// removeRows are the lines of a remove plan: the refusals, one per place, with what was not
// checked; or what removing writes.
func removeRows(plan *glossary.RemovePlan) []string {
	var rows []string
	if plan.Refused() {
		rows = append(rows, "Nothing is written.")
		for _, r := range plan.Refusals {
			rows = append(rows, "- "+r.Message)
		}
		for _, f := range plan.Findings {
			if f.Blocks {
				rows = append(rows, "- "+f.Message)
			}
		}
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
	set, err := glossary.OpenAll(m.root)
	if err != nil {
		return m.closeGlossaryDialog().showToast(toastError, "Glossary not read", err.Error(), true)
	}
	plan, err := set.PlanRename(m.root, d.query, strings.TrimSpace(d.input.Value()), glossary.NewDependentCheck(m.root))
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
		var rows []string
		for _, line := range strings.Split(plan.RefusalText(), "\n") {
			rows = append(rows, "- "+line)
		}
		return append([]string{"Nothing is written."}, rows...)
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
		m.gdlg = glossaryDialog{title: d.title, query: d.query, input: d.input} // back to the name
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
	if err != nil {
		return m.showToast(toastError, "Nothing written", err.Error(), true)
	}
	set, err := glossary.OpenAll(m.root)
	if err != nil {
		return m.showToast(toastError, "Written, glossary not read again", err.Error(), true)
	}
	m = m.reloadGlossary(set)
	return m.showToast(toastInfo, done, "", false)
}

// reloadGlossary shows the tree of set; the cursor stays on its node, or on the row where the
// node was when it is gone.
func (m model) reloadGlossary(set *glossary.Set) model {
	was, key := m.gloss.cursor, m.gloss.cursorKey()
	m.gloss.set = set
	m = m.rebuildGlossary()
	if m.gloss.cursorKey() != key {
		m.gloss.cursor = min(was, max(len(m.gloss.rows)-1, 0))
	}
	return m
}

// addMarker is the marker key: the collection under the cursor puts its empty marker pair into the
// buffer. The entry has no file; its export is the pair.
func (m model) addMarker() (tea.Model, tea.Cmd) {
	n := m.gloss.focused()
	if n == nil || n.rec == nil || n.reg != m.gloss.set.Own || (n.kind != nodeCollection && n.kind != nodeColRef) {
		return m.showToast(toastWarn, "Marker: no collection selected", "Put the cursor on a collection of this project.", false)
	}
	handle := m.gloss.set.Own.HandleOf(n.rec)
	e := bufferEntry{
		id: "glossary-marker:" + handle, Title: n.rec.Name, Type: "glossary block marker",
		Description: "Place both marker lines in a Markdown document, then run `okf glossary update`: it fills the block.",
		Export:      glossary.MarkerPair(handle),
	}
	if m.buf.has(e.id) {
		return m.showToast(toastInfo, "Marker already in the buffer", handle, false)
	}
	m.buf = m.buf.toggle(e)
	return m.showToast(toastInfo, "Marker in the buffer", handle+": open the buffer (b) to place it", false)
}

// dialogWidth is the outer width of the dialog box.
func (m model) dialogWidth() int { return clampModalWidth(76, m.width) }

// dialogLines are the rows of the dialog wrapped to the box.
func (m model) dialogLines() []string {
	var lines []string
	for _, r := range m.gdlg.rows {
		indent := ""
		if strings.HasPrefix(r, "- ") { // a wrapped place hangs under its text
			indent = "  "
		}
		for i, l := range strings.Split(wrapText(r, m.dialogWidth()-4-len(indent)), "\n") {
			if i > 0 {
				l = indent + l
			}
			lines = append(lines, l)
		}
	}
	return lines
}

// dialogRows is the number of rows the box shows at once: what the terminal leaves after the
// frame of the box, the title, the hint and the scroll line.
func (m model) dialogRows() int {
	if m.height <= 0 {
		return 12
	}
	return min(14, max(m.height-10, 3))
}

// glossaryDialogBox is the glossary dialog.
func (m model) glossaryDialogBox() string {
	d := m.gdlg
	hint := func(key, what string) string { return theme.Accent.Render(key) + theme.Dim.Render(": "+what+"   ") }
	if d.stage == stageName {
		body := "\n" + theme.Dim.Render(d.query) + "\n" + theme.Dim.Render("New name: ") + d.input.View() + "\n\n" +
			hint("enter", "show the plan") + hint("esc", "cancel")
		return modalBox(theme.Header.Render(d.title)+body, m.dialogWidth(), theme.Mauve)
	}
	lines := m.dialogLines()
	rows := m.dialogRows()
	start := min(d.scroll, max(len(lines)-rows, 0))
	shown := lines[start:min(start+rows, len(lines))]
	body := "\n" + strings.Join(shown, "\n") + "\n"
	if len(lines) > rows {
		body += theme.Muted.Render(fmt.Sprintf("↑/↓ rows %d-%d of %d", start+1, start+len(shown), len(lines))) + "\n"
	}
	body += "\n"
	border := theme.Mauve
	if d.remove {
		border = theme.Red
	}
	switch {
	case d.stage == stageRefused && d.remove:
		body += hint("esc", "close")
	case d.stage == stageRefused:
		body += hint("esc", "change the name")
	case d.remove:
		body += hint("enter/y", "remove") + hint("esc/n", "cancel")
	default:
		body += hint("enter/y", "rename") + hint("esc/n", "change the name")
	}
	title := d.title
	if d.stage == stageRefused {
		title += ": refused"
		border = theme.Red
	}
	return modalBox(theme.Header.Render(title)+body, m.dialogWidth(), border)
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
