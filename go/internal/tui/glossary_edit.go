// Card editing of the glossary view: each editable card of an own term carries a key in its frame
// (s Status, n Language-neutral, c Summary, d Description, i Aliases, x Avoid, p Parents and
// o Collections in Relations, u References). Status and Language-neutral open a value menu, Summary
// and Description the text box (overlayText), the multi-value fields the text box as a line editor
// with one value per line, in the syntax of the CLI. Every choice saves at once as one `set` with
// that one field, through Set.PlanSet and Plan.Apply, the two calls `okf glossary set` makes;
// Collections, which `set` does not change, saves as the `unassign` and `assign` plans of the CLI,
// one after the other. A plan that breaks something in another register waits in a confirmation
// box (enter writes anyway, esc discards); warnings of the own register become the notice of the
// write.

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

// cardField is one editable field: the label of its card, its key and the field of `set` it changes.
// The Relations card holds two fields, each with its own key.
type cardField struct {
	label, key, field string
	binding           keybind.Binding
}

// cardFields are the editable fields of an own term.
func cardFields() []cardField {
	return []cardField{
		{"Status", "s", "status", keys.GlossaryStatus},
		{"Language-neutral", "n", "language_neutral", keys.GlossaryNeutral},
		{"Summary", "c", "summary", keys.GlossarySummary},
		{"Description", "d", "description", keys.GlossaryDescription},
		{"Aliases", "i", "aliases", keys.GlossaryAliases},
		{"Avoid", "x", "avoid", keys.GlossaryAvoid},
		{"Relations", "p", "parents", keys.GlossaryParents},
		{"Relations", "o", "collections", keys.GlossaryCollections},
		{"References", "u", "references", keys.GlossaryReferences},
	}
}

// opens reports whether the key of the field works on the own term n. `set` takes only approved for
// a status, so an approved term has no value to move to: its Status card shows no key and no arrow.
func (f cardField) opens(n *gnode) bool {
	return f.field != "status" || n.rec.Status != glossary.StatusApproved
}

// editable reports whether node n is a term of the own register, the only node with card keys.
func (m model) editable(n *gnode) bool {
	return n != nil && n.kind == nodeTerm && n.ref == nil && n.rec != nil && n.rec.Kind == glossary.KindTerm && n.reg == m.gloss.set.Own
}

// cardKeys maps the label of each editable card of node n to its keys, space-separated in the order
// of the fields of the card; nil for a node without keys.
func (m model) cardKeys(n *gnode) map[string]string {
	if !m.editable(n) {
		return nil
	}
	out := map[string]string{}
	for _, f := range cardFields() {
		if f.opens(n) {
			out[f.label] = strings.TrimSpace(out[f.label] + " " + f.key)
		}
	}
	return out
}

// cardGrid is the field table of the cards of an own term, in screen order: rows top down, fields
// left to right (FRM-22).
var cardGrid = [][]string{{"status", "language_neutral"}, {"aliases", "avoid"}, {"summary"}, {"description"},
	{"parents", "collections"}, {"references"}}

// detailGrid is cardGrid for node n without the fields that do not open on it and without empty
// rows; nil for a node that is not editable.
func (m model) detailGrid(n *gnode) [][]string {
	if !m.editable(n) {
		return nil
	}
	var out [][]string
	for _, row := range cardGrid {
		var r []string
		for _, f := range row {
			if (cardField{field: f}).opens(n) {
				r = append(r, f)
			}
		}
		if len(r) > 0 {
			out = append(out, r)
		}
	}
	return out
}

// detailFields are the focusable card fields of the node under the cursor, in tab order.
func (m model) detailFields() []string {
	return slices.Concat(m.detailGrid(m.gloss.focused())...)
}

// keyCard opens the editor of the field whose key msg is, on the node under the cursor; ok is false
// for any other key or a node without keys.
func (m model) keyCard(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	n := m.gloss.focused()
	if !m.editable(n) {
		return m, nil, false
	}
	for _, f := range cardFields() {
		if keybind.Matches(msg, f.binding) && f.opens(n) {
			next, cmd := m.editField(n, f)
			return next, cmd, true
		}
	}
	return m, nil, false
}

// editField opens the editor of field f of the own term n: the value menu, the text box, or the
// text box as a line editor. A card key and enter on the focused field both land here.
func (m model) editField(n *gnode, f cardField) (tea.Model, tea.Cmd) {
	save := func(m model, c string) (tea.Model, tea.Cmd) { return m.saveField(m.fieldEdit(n.rec, f), c) }
	switch f.field {
	case "status":
		next := m.openValueMenu("Status", []string{n.rec.Status, glossary.StatusApproved}, n.rec.Status, "save", save)
		return next, nil
	case "language_neutral":
		next := m.openValueMenu("Language-neutral", []string{"true", "false"}, fmt.Sprint(n.rec.LanguageNeutral), "save", save)
		return next, nil
	}
	next, cmd := m.openCardText(n.rec.ID, f, m.cardText(n.rec, f))
	return next, cmd
}

// fieldEdit names field f of the own term rec.
func (m model) fieldEdit(rec *glossary.Record, f cardField) fieldEdit {
	return fieldEdit{term: m.gloss.set.Own.HandleOf(rec) + "#" + rec.ID, name: rec.Name, field: f.field}
}

// ownTerm is the term of the own register with the ID, nil when the register holds none (any
// more).
func (m model) ownTerm(id string) *glossary.Record {
	for _, rec := range m.gloss.set.Own.ByID(id) {
		if rec.Kind == glossary.KindTerm {
			return rec
		}
	}
	return nil
}

// cardText is the text of the text field f of rec as the box shows it: the text itself, or the
// values of a multi-value field, one per line.
func (m model) cardText(rec *glossary.Record, f cardField) string {
	switch f.field {
	case "summary":
		return rec.Summary
	case "description":
		return rec.Description
	}
	return strings.Join(m.listValues(rec, f.field), "\n")
}

// openCardText opens the text box of the field f of the own term with the ID id and the text
// initial: the register's text on opening, the typed text when a save came back (FRM-39). A save
// that the core refuses, or whose write fails, opens the box again with the text (fieldPlan.retry).
// The closures hold values only and find the term again in the register of the moment: a term that
// is gone is a toast that names the text, which the author keeps.
func (m model) openCardText(id string, f cardField, initial string) (model, tea.Cmd) {
	rec := m.ownTerm(id)
	if rec == nil {
		return m.showToast(toastError, "Not written: the term is gone", f.label+" text: "+initial, true)
	}
	edit, was := m.fieldEdit(rec, f), m.cardText(rec, f)
	isText := f.field == "summary" || f.field == "description"
	title := f.label + ": " + rec.Name
	switch {
	case f.field == "collections":
		title = "Collections: " + rec.Name + " · direct memberships, one per line"
	case !isText:
		title = strings.ToUpper(f.field[:1]) + f.field[1:] + ": " + rec.Name + " · one per line"
	}
	return m.openText("card", title, initial, func(m model, text string) (model, tea.Cmd) {
		var r *fieldPlan
		switch {
		case !isText:
			now := lineValues(text)
			if slices.Equal(now, lineValues(was)) {
				return m, nil
			}
			if f.field != "collections" {
				r = m.planField(edit, strings.Join(now, ", "))
				break
			}
			changes := m.membershipChanges(id, now)
			if len(changes) == 0 { // the same collections, in another order or spelling
				return m, nil
			}
			r = m.planMembership(edit, changes)
		// The text area shows a tab as four spaces: a text the author did not change keeps its tabs.
		case text == strings.ReplaceAll(was, "\t", "    "):
			return m, nil
		default:
			r = m.planField(edit, text)
		}
		r.draft = f.label + " text: " + text
		r.retry = func(m model) (model, tea.Cmd) { return m.openCardText(id, f, text) }
		next, cmd := m.savePlan(r)
		return next.(model), cmd
	})
}

// listValues are the values of the multi-value field of rec, one per line, each as `set` (or
// `assign`) takes it: aliases as name@lang, references as type=target, parents and collections as
// the pointer of the own register (the handle, or the target of a term reference).
func (m model) listValues(rec *glossary.Record, field string) []string {
	own := m.gloss.set.Own
	var out []string
	switch field {
	case "aliases":
		for _, a := range rec.Aliases {
			if a.Lang != "" {
				a.Name += "@" + a.Lang
			}
			out = append(out, a.Name)
		}
	case "avoid":
		out = slices.Clone(rec.Avoid)
	case "references":
		for _, r := range rec.References {
			out = append(out, r.Type+"="+r.Target)
		}
	case "parents":
		out = own.Pointers(rec.Parents)
	case "collections":
		out = own.Pointers(m.collectionsOf(rec.ID))
	}
	return out
}

// collectionsOf are the IDs of the own collections that hold the record id directly.
func (m model) collectionsOf(id string) []string {
	var out []string
	for _, c := range m.gloss.set.Own.OfKind(glossary.KindCollection) {
		if slices.Contains(c.Members, id) {
			out = append(out, c.ID)
		}
	}
	return out
}

// lineValues are the values of the line editor: one per line, trimmed, empty lines dropped.
func lineValues(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// memberChange is one `assign` (or `unassign`) of the term to a collection.
type memberChange struct {
	collection string
	assign     bool
}

// membershipChanges compares the collections that hold the record id with the lines of the editor,
// by ID: a line resolves to its collection (name, alias, handle or ID), a line that resolves to
// none stays as typed, so that its plan refuses it. The result unassigns the dropped collections,
// then assigns each new one once.
func (m model) membershipChanges(id string, lines []string) []memberChange {
	own := m.gloss.set.Own
	was := m.collectionsOf(id)
	var now []string
	var out []memberChange
	for _, l := range lines {
		key := l
		if c, err := own.Collection(l); err == nil {
			key = c.ID
		}
		if slices.Contains(now, key) {
			continue
		}
		now = append(now, key)
		if !slices.Contains(was, key) {
			out = append(out, memberChange{l, true})
		}
	}
	var drop []memberChange
	for _, c := range was {
		if !slices.Contains(now, c) {
			shown, _ := own.Pointer(c)
			drop = append(drop, memberChange{shown, false})
		}
	}
	return append(drop, out...)
}

// planMembership plans every change before anything is written, each as the CLI does (`okf
// glossary assign|unassign <collection> <term>`) on the register its predecessor leaves (Set.After).
// Planning stops at the first refusal: the save then writes nothing.
func (m model) planMembership(edit fieldEdit, changes []memberChange) *fieldPlan {
	r, set := &fieldPlan{edit: edit}, m.gloss.set
	for _, c := range changes {
		plan := (*glossary.Set).PlanUnassign
		if c.assign {
			plan = (*glossary.Set).PlanAssign
		}
		p := plan(set, c.collection, edit.term, glossary.NewDependentCheck(m.root))
		r.plans = append(r.plans, p)
		if p.Refused() {
			break
		}
		next, err := set.After(p)
		if err != nil {
			p.Refusals = append(p.Refusals, glossary.Refusal{Message: err.Error()})
			break
		}
		set = next
	}
	return r
}

// fieldEdit names one field of one own term: the query of the plan, the name of the notice.
type fieldEdit struct{ term, name, field string }

// valueMenu is the state of overlayValueMenu: the choices of one value, the cursor on one of them;
// pick applies a new choice, verb is what enter does ("save" or "apply") in the footer of the box.
type valueMenu struct {
	pick    func(m model, choice string) (tea.Model, tea.Cmd)
	verb    string
	title   string
	options []string
	current string
	cursor  int
}

func (m model) openValueMenu(title string, options []string, current, verb string, pick func(model, string) (tea.Model, tea.Cmd)) model {
	vm := valueMenu{pick: pick, verb: verb, title: title, options: options, current: current}
	for i, o := range options {
		if o == current {
			vm.cursor = i
		}
	}
	m.overlay, m.vmenu = overlayValueMenu, vm
	return m
}

// keyValueMenu handles a key while the value menu is open (full capture): up and down move, enter
// applies a new choice at once (enter on the current value only closes), esc closes without a change.
func (m model) keyValueMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	vm := m.vmenu
	switch {
	case keybind.Matches(msg, keys.Up):
		m.vmenu.cursor = max(vm.cursor-1, 0)
	case keybind.Matches(msg, keys.Down):
		m.vmenu.cursor = min(vm.cursor+1, len(vm.options)-1)
	case keybind.Matches(msg, keys.Open):
		m.overlay, m.vmenu = overlayNone, valueMenu{}
		if choice := vm.options[vm.cursor]; choice != vm.current {
			return vm.pick(m, choice)
		}
	case keybind.Matches(msg, keys.Back):
		m.overlay, m.vmenu = overlayNone, valueMenu{}
	}
	return m, nil
}

// valueMenuBox is the value menu: one row per choice, the current one marked.
func (m model) valueMenuBox() string {
	vm := m.vmenu
	rows := make([]string, len(vm.options))
	for i, o := range vm.options {
		row := "  " + o
		if i == vm.cursor {
			row = theme.Accent.Render("▸ ") + theme.Header.Render(o)
		}
		if o == vm.current {
			row += theme.Label.Render(" (current)")
		}
		rows[i] = row
	}
	footer := renderBindings([]keybind.Binding{keys.Up, keys.Down, relabel(keys.Open, vm.verb), relabel(keys.Back, "cancel")})
	return modalPanel("Set "+strings.ToLower(vm.title), strings.Join(rows, "\n"), footer, m.modalWidth(modalSmall), theme.BorderFocus)
}

// fieldPlan is the plan of one field save: one `set`, or for Collections the unassign and assign
// plans in the order they are written, all made before the first write.
type fieldPlan struct {
	edit  fieldEdit
	plans []*glossary.Plan
	retry func(model) (model, tea.Cmd) // reopens the box of the text; nil for a menu choice
	draft string                       // names the typed text for a toast that cannot reopen the box
}

// refused is the first refused plan, nil when none is.
func (r *fieldPlan) refused() *glossary.Plan {
	for _, p := range r.plans {
		if p.Refused() {
			return p
		}
	}
	return nil
}

// changes reports whether any plan changes the register.
func (r *fieldPlan) changes() bool {
	return slices.ContainsFunc(r.plans, func(p *glossary.Plan) bool { return len(p.Changes) > 0 })
}

// findings are the non-blocking findings of the plans that hold the write (dependent, or of no kind:
// the check fails closed), or with hold false the warnings of the own register: the notice of a
// write. What the check could not look at (FindingNotChecked) is neither.
func (r *fieldPlan) findings(hold bool) []string {
	var out []string
	for _, p := range r.plans {
		for _, f := range p.Findings {
			holds := f.Kind == glossary.FindingDependent || f.Kind == glossary.FindingUnknown
			if !f.Blocks && holds == hold && f.Kind != glossary.FindingNotChecked {
				out = append(out, f.Message)
			}
		}
	}
	return out
}

func (r *fieldPlan) held() bool { return r.refused() == nil && len(r.findings(true)) > 0 }

// planField plans `set <term> <field>=<value>`, the plan the CLI makes.
func (m model) planField(edit fieldEdit, value string) *fieldPlan {
	p := m.gloss.set.PlanSet(edit.term, []string{edit.field + "=" + value}, glossary.NewDependentCheck(m.root))
	return &fieldPlan{edit: edit, plans: []*glossary.Plan{p}}
}

// saveField saves one field through its `set` plan.
func (m model) saveField(edit fieldEdit, value string) (tea.Model, tea.Cmd) {
	return m.savePlan(m.planField(edit, value))
}

// savePlan saves a planned field: a refusal is an error notice and brings the typed text back; a
// plan that breaks something in another register waits in the confirmation box; any other plan is
// written at once.
func (m model) savePlan(r *fieldPlan) (tea.Model, tea.Cmd) {
	switch {
	case r.refused() != nil:
		m, toast := m.showToast(toastError, "Refused, nothing written", r.refused().RefusalText(), true)
		if r.retry == nil {
			return m, toast
		}
		m, box := r.retry(m)
		return m, tea.Batch(toast, box)
	case !r.changes():
		return m.showToast(toastInfo, "No change", "The register already holds this value.", false)
	case r.held():
		m.overlay, m.pending = overlayFieldConfirm, r
		return m, nil
	}
	return m.writeField(r)
}

// keyFieldConfirm handles a key while the confirmation box is open: enter or y writes, esc or n
// discards (the box of the text comes back, where there is one), ↑/↓/pgup/pgdn scroll the findings.
// While another write runs the box stays, so the plan is not lost.
func (m model) keyFieldConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	r := m.pending
	lines := m.fieldConfirmLines()
	if scroll, ok := m.scrolled(msg, m.fieldScroll, len(lines)); ok {
		m.fieldScroll = scroll
		return m, nil
	}
	switch {
	case keybind.Matches(msg, keys.Confirm):
		if m.writing {
			return m.refuseWrite(nil)
		}
		m.overlay, m.pending, m.fieldScroll = overlayNone, nil, 0
		return m.writeField(r)
	case keybind.Matches(msg, keys.Cancel):
		m.overlay, m.pending, m.fieldScroll = overlayNone, nil, 0
		m, toast := m.showToast(toastInfo, "Discarded", "Nothing written.", false)
		if r.retry == nil {
			return m, toast
		}
		m, box := r.retry(m)
		return m, tea.Batch(toast, box)
	}
	return m, nil
}

// fieldConfirmLines are the findings of the held plan, wrapped to the box.
func (m model) fieldConfirmLines() []string {
	w := m.modalWidth(modalLarge) - 4
	var lines []string
	for _, f := range m.pending.findings(true) {
		for i, l := range strings.Split(wrapText(f, w-2), "\n") {
			lead := "• "
			if i > 0 {
				lead = "  "
			}
			lines = append(lines, lead+l)
		}
	}
	return lines
}

// fieldConfirmBox lists what the held plan breaks in other registers, scrolled by the user when
// the findings are longer than the box.
func (m model) fieldConfirmBox() string {
	body := m.scrollBody(m.fieldConfirmLines(), m.fieldScroll)
	footer := renderBindings([]keybind.Binding{relabel(keys.Confirm, "write anyway"), relabel(keys.Cancel, "discard")})
	title := lipgloss.NewStyle().Foreground(theme.Warn).Render("Changes in other registers: " + m.pending.edit.field + " of " + m.pending.edit.name)
	return m.stableBox(title, body, footer, theme.Warn)
}

// writeField starts the write of the plans in order, off the UI loop. The answer is
// registerWrittenMsg (handleRegisterWritten).
func (m model) writeField(r *fieldPlan) (tea.Model, tea.Cmd) {
	next, cmd := m.startWrite(r.write(m.root))
	return next, cmd
}

// registerWrite is one write to the registers of root: steps run in order and stop at the first
// failure. done and context are the success toast, notices the non-blocking warnings that make it a
// warning instead. retry, when set, puts back the box the user typed the text in: it runs when
// the write failed and no other overlay is open, so the text is not lost (FRM-39); draft names
// that text for the toast when it cannot.
//
// A write holds steps, not glossary.Plans: the rename is a glossary.RenamePlan, whose Apply also
// rewrites documents and is no Plan. The glossary dialog is Large (modalLarge) because the plan
// of a rename or remove is text that scrolls.
type registerWrite struct {
	root          string
	steps         []func(root string) error
	done, context string
	notices       []string
	retry         func(model) (model, tea.Cmd)
	draft         string
}

// startWrite runs w off the UI loop. One write runs at a time: the plans of a second would be made
// on a register the first is about to change, and the later answer would overwrite the earlier
// one. While one runs, the new save is refused and its box comes back (refuseWrite).
func (m model) startWrite(w registerWrite) (model, tea.Cmd) {
	if m.writing {
		return m.refuseWrite(w.retry)
	}
	m.writing = true
	return m, writeRegisterCmd(w)
}

// refuseWrite is the toast of a save that came while a write runs. retry, when set, puts back the
// box of the text; a box that stays open (a dialog) passes nil.
func (m model) refuseWrite(retry func(model) (model, tea.Cmd)) (model, tea.Cmd) {
	m, toast := m.showToast(toastWarn, "A write is still running", "Nothing written; save again when it has finished.", false)
	if retry == nil || m.overlay != overlayNone {
		return m, toast
	}
	m, box := retry(m)
	return m, tea.Batch(toast, box)
}

// registerWrittenMsg is the answer of a registerWrite: how many steps landed, the failure of the
// next one, and the registers read again from the disk (after a write and after a drift alike, the
// core then writes nothing), so that the next save plans on the disk.
type registerWrittenMsg struct {
	registerWrite
	written int
	err     error
	set     *glossary.Set
	readErr error
}

// writeRegisterCmd runs w off the UI loop. It holds values only: the root and the plans, which
// nothing else touches until the answer arrives.
func writeRegisterCmd(w registerWrite) tea.Cmd {
	return func() tea.Msg {
		msg := registerWrittenMsg{registerWrite: w}
		for _, step := range w.steps {
			if msg.err = step(w.root); msg.err != nil {
				break
			}
			msg.written++
		}
		msg.set, msg.readErr = glossary.OpenAll(w.root)
		return msg
	}
}

// handleRegisterWritten shows the result and ends the running write. An answer for another root
// than the active one (fileID, as the root menu compares) only toasts, naming its root: the
// glossary on screen is the one of the active root, and a box of the old root must not come back.
// On a failure the box of the text comes back (registerWrite.retry); where another overlay is open,
// that overlay stays and the toast names the text.
func (m model) handleRegisterWritten(msg registerWrittenMsg) (model, tea.Cmd) {
	m.writing = false
	here := fileID(msg.root) == fileID(m.root)
	if here && msg.readErr == nil {
		m = m.reloadGlossary(msg.set)
	}
	kind, title, context, sticky := msg.outcome()
	if !here {
		context = strings.TrimSuffix(tildePath(msg.root)+"\n"+context, "\n")
	}
	if msg.err != nil && msg.draft != "" && (!here || msg.retry == nil || m.overlay != overlayNone) {
		context += "\n" + msg.draft
	}
	m, toast := m.showToast(kind, title, context, sticky)
	if msg.err == nil || !here || msg.retry == nil || m.overlay != overlayNone {
		return m, toast
	}
	m, box := msg.retry(m)
	return m, tea.Batch(toast, box)
}

// outcome is the toast of the answer.
func (msg registerWrittenMsg) outcome() (kind toastKind, title, context string, sticky bool) {
	switch {
	case msg.err != nil && msg.written > 0:
		return toastError, fmt.Sprintf("Partly written: %d of %d steps", msg.written, len(msg.steps)), msg.err.Error(), true
	case msg.err != nil:
		return toastError, "Not written", msg.err.Error(), true
	case msg.readErr != nil:
		return toastError, "Written, glossary not read again", msg.readErr.Error(), true
	case len(msg.notices) > 0:
		return toastWarn, "Written with a warning", strings.Join(msg.notices, "\n"), true
	}
	return toastInfo, msg.done, msg.context, false
}

// write is the registerWrite of the plans on root: the warnings of the own register become the
// notice of the write.
func (r *fieldPlan) write(root string) registerWrite {
	w := registerWrite{root: root, done: "Written", context: r.edit.name + ": " + r.edit.field + " changed", notices: r.findings(false), retry: r.retry, draft: r.draft}
	for _, p := range r.plans {
		w.steps = append(w.steps, p.Apply)
	}
	return w
}
