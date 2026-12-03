// The term form: overlayTermForm edits the fields of an own term of the glossary view. It is an
// adapter on the core: ctrl+s sends the fields the author changed as one `set`, through
// Set.PlanSet and Plan.Apply, the same two calls `okf glossary set` makes. The form has no write
// path of its own and no name field: a name changes only through rename. The summary and the
// description may span lines, which a one-line input cannot hold: they are edited in the text box
// (overlayText), which has the size of the form.

package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// formRow is one field of the form. A one-line field keeps its text in the input; the multi-line
// fields, summary and description, keep it in text, and their input only shows it on one line (a
// break as ↵). was is the text as the form opened.
type formRow struct {
	name  string
	in    textinput.Model
	was   string
	multi bool
	text  string
}

func (r formRow) value() string {
	if r.multi {
		return r.text
	}
	return r.in.Value()
}

// show puts the text of a multi-line row into its input, on one line.
func (r *formRow) show() {
	r.in.SetValue(strings.NewReplacer("\r", "", "\n", "↵", "\t", " ").Replace(r.text))
	r.in.CursorStart()
}

// formResult is the plan of one save. A plan without refusal that breaks something in another
// register (a FindingDependent) is held: the next ctrl+s with the same assignments writes it.
type formResult struct {
	assignments []string
	plan        *glossary.Plan
}

// findings are the non-blocking findings of the plan that hold the write (dependent, or of no kind:
// the check fails closed), or with hold false the others: the preview of a held plan, and the
// notice of a write.
func (r *formResult) findings(hold bool) []string {
	var out []string
	for _, f := range r.plan.Findings {
		holds := f.Kind == glossary.FindingDependent || f.Kind == glossary.FindingUnknown
		if !f.Blocks && holds == hold {
			out = append(out, f.Message)
		}
	}
	return out
}

func (r *formResult) held() bool { return !r.plan.Refused() && len(r.findings(true)) > 0 }

// termForm is the state of overlayTermForm. seq numbers the opening, so the scroll tick of a
// closed form does not drive the next one; ticking tells that a tick is scheduled.
type termForm struct {
	term    string // the handle#id of the term, the query of the plan
	name    string
	rows    []formRow
	cursor  int
	tick    int
	seq     int
	ticking bool
	result  *formResult
}

// formTickMsg moves the scroll of the rows that do not have the focus one step.
type formTickMsg struct{ seq int }

const (
	formTickEvery  = 500 * time.Millisecond
	formLabelW     = 17 // the longest field name, language_neutral, and a space
	marqueeRest    = 4  // ticks a scrolled value rests at its end
	summaryKey     = "summary"
	descriptionKey = "description"
)

func formTick(seq int) tea.Cmd {
	return tea.Tick(formTickEvery, func(time.Time) tea.Msg { return formTickMsg{seq} })
}

// openTermForm opens the form on the own term under the cursor of the glossary view.
func (m model) openTermForm() (tea.Model, tea.Cmd) {
	n, set := m.gloss.focused(), m.gloss.set
	switch {
	case n == nil || n.kind != nodeTerm || n.rec.Kind != glossary.KindTerm:
		return m.showToast(toastWarn, "Edit", "Select a term first.", false)
	case n.reg != set.Own:
		return m.showToast(toastWarn, "Read-only term", "The term belongs to project "+n.reg.Scope+", change it there.", false)
	}
	f := termForm{term: set.Own.HandleOf(n.rec) + "#" + n.rec.ID, name: n.rec.Name, seq: m.termForm.seq + 1}
	for _, field := range set.FormFields(n.rec) {
		r := formRow{name: field.Name, was: field.Value, multi: field.Name == descriptionKey || field.Name == summaryKey, text: field.Value}
		r.in = textinput.New()
		r.in.Prompt, r.in.CharLimit, r.in.Width = "", 0, m.formValueW()-1
		if r.multi {
			r.show()
		} else {
			r.in.SetValue(field.Value)
			r.in.CursorStart()
		}
		f.rows = append(f.rows, r)
	}
	m.overlay, m.termForm = overlayTermForm, f
	return m.withFormTick(m.focusFormRow())
}

// focusFormRow focuses the input of the row under the cursor; a multi-line row (summary, description) has no input to focus.
func (m model) focusFormRow() tea.Cmd {
	if r := &m.termForm.rows[m.termForm.cursor]; !r.multi {
		return r.in.Focus() // in place: the caller owns the slice (a fresh form, or a clone)
	}
	return nil
}

// assignments are the fields whose text the author changed, as the arguments of `set`.
func (f termForm) assignments() []string {
	var out []string
	for _, r := range f.rows {
		if r.value() != r.was {
			out = append(out, r.name+"="+r.value())
		}
	}
	return out
}

// keyTermForm handles a key while the form is open (full capture): ctrl+s saves, esc closes, tab
// and enter step to the next field (enter opens the text box on the summary or the description),
// shift+tab to the previous one; every other key goes to the field under the cursor.
func (m model) keyTermForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := m.termForm
	switch {
	case keybind.Matches(msg, keys.TextSave):
		return m.saveTermForm()
	case keybind.Matches(msg, keys.Back):
		m.overlay, m.termForm = overlayNone, termForm{seq: f.seq}
		return m, nil
	case keybind.Matches(msg, keys.Run) && f.rows[f.cursor].multi:
		return m.editFormText()
	case keybind.Matches(msg, keys.FocusIn), keybind.Matches(msg, keys.Run):
		return m.stepForm(1)
	case keybind.Matches(msg, keys.FocusOut):
		return m.stepForm(-1)
	case f.rows[f.cursor].multi:
		return m, nil
	}
	rows := slices.Clone(f.rows) // the model is copied by value: do not write into the shared slice
	var cmd tea.Cmd
	rows[f.cursor].in.Width = m.formValueW() - 1 // as drawn: the cursor stays in view while the author types
	rows[f.cursor].in, cmd = rows[f.cursor].in.Update(msg)
	m.termForm.rows = rows
	return m.withFormTick(cmd)
}

// stepForm moves the cursor to the next or previous field, wrapping at both ends.
func (m model) stepForm(delta int) (tea.Model, tea.Cmd) {
	f := &m.termForm
	rows := slices.Clone(f.rows)
	rows[f.cursor].in.Blur()
	f.cursor = (f.cursor + delta + len(rows)) % len(rows)
	f.rows = rows
	return m.withFormTick(m.focusFormRow())
}

// editFormText opens the text box on the multi-line field under the cursor, summary or
// description. Saving puts the text back into the row and returns to the form; esc returns to the
// form with the row as it was.
func (m model) editFormText() (tea.Model, tea.Cmd) {
	at := m.termForm.cursor
	back := func(m model) (model, tea.Cmd) {
		m.overlay = overlayTermForm
		next, cmd := m.withFormTick(nil)
		return next.(model), cmd
	}
	title := strings.ToUpper(m.termForm.rows[at].name[:1]) + m.termForm.rows[at].name[1:] + ": " + m.termForm.name
	m, cmd := m.openText("termform", title, m.termForm.rows[at].text, func(m model, text string) (model, tea.Cmd) {
		rows := slices.Clone(m.termForm.rows)
		// The text area shows a tab as four spaces: a text the author did not change keeps its tabs.
		if text != strings.ReplaceAll(rows[at].text, "\t", "    ") {
			rows[at].text = text
		}
		rows[at].show()
		m.termForm.rows = rows
		return back(m)
	})
	m.text.cancel = back
	return m, cmd
}

// saveTermForm is ctrl+s: it plans the changed fields as one `set`, the plan the CLI makes. A
// refused plan stays in the form. A plan that breaks something in another register is held, with
// its preview in the form, until a second ctrl+s with the same fields; any other plan is written at
// once.
func (m model) saveTermForm() (tea.Model, tea.Cmd) {
	f := m.termForm
	assignments := f.assignments()
	if len(assignments) == 0 {
		return m.showToast(toastInfo, "Nothing changed", "Change a field first.", false)
	}
	if r := f.result; r != nil && r.held() && slices.Equal(r.assignments, assignments) {
		return m.writeTermForm(r)
	}
	r := &formResult{assignments, m.gloss.set.PlanSet(f.term, assignments, glossary.NewDependentCheck(m.root))}
	m.termForm.result = r
	switch {
	case r.plan.Refused() || r.held():
		return m, nil
	case len(r.plan.Changes) == 0:
		return m.showToast(toastInfo, "No change", "The register already holds these values.", false)
	}
	return m.writeTermForm(r)
}

// writeTermForm applies the plan, closes the form and shows the register again. The warnings of the
// plan that are no preview, those of the own register and what the check could not look at, become
// the notice of the write.
func (m model) writeTermForm(r *formResult) (tea.Model, tea.Cmd) {
	if err := r.plan.Apply(m.root); err != nil {
		return m.showToast(toastError, "Not written", err.Error(), true)
	}
	name := m.termForm.name
	m.overlay, m.termForm = overlayNone, termForm{seq: m.termForm.seq}
	set, err := glossary.OpenAll(m.root)
	if err != nil {
		return m.showToast(toastError, "Glossary not read", err.Error(), true)
	}
	m = m.showGlossary(set)
	if notices := r.findings(false); len(notices) > 0 {
		return m.showToast(toastWarn, "Written with a warning", strings.Join(notices, "\n"), true)
	}
	return m.showToast(toastInfo, "Written", name+" changed", false)
}

// formValueW is the width of the value column of the form.
func (m model) formValueW() int { return max(m.stableWidth()-2-formLabelW-2, 8) } // box padding, label, cursor mark

// scrolls reports whether row i is shown scrolled: every row without the focus, and the multi-line
// row, which has no cursor to follow, whatever it is.
func (f termForm) scrolls(i int) bool { return i != f.cursor || f.rows[i].multi }

// formOverflows reports whether a row that scrolls holds a value longer than its column.
func (m model) formOverflows() bool {
	w := m.formValueW()
	for i, r := range m.termForm.rows {
		if m.termForm.scrolls(i) && ansi.StringWidth(r.in.Value()) > w {
			return true
		}
	}
	return false
}

// withFormTick starts the scroll tick when a row overflows and none is running.
func (m model) withFormTick(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	if m.overlay == overlayTermForm && !m.termForm.ticking && m.formOverflows() {
		m.termForm.ticking = true
		cmd = tea.Batch(cmd, formTick(m.termForm.seq))
	}
	return m, cmd
}

// handleFormTick advances the scroll and schedules the next step while a row still overflows. A
// tick that finds the form closed, or hidden behind the text box, ends the chain; the form starts
// it again when it comes back.
func (m model) handleFormTick(msg formTickMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.termForm.seq {
		return m, nil
	}
	if m.overlay != overlayTermForm || !m.formOverflows() {
		m.termForm.ticking = false
		return m, nil
	}
	m.termForm.tick++
	return m, formTick(msg.seq)
}

// marquee is what shows of value in w cells at the given tick. A value that fits stands still; a
// longer one scrolls cell by cell to its end and rests there before it starts over, so every part
// of it comes into view.
func marquee(value string, w, tick int) string {
	total := ansi.StringWidth(value)
	if total <= w {
		return value
	}
	steps := total - w
	offset := min(tick%(steps+marqueeRest), steps)
	return ansi.Truncate(ansi.TruncateLeft(value, offset, ""), w, "…")
}

// termFormBox is the form overlay: a row per field, the plan's refusals or preview, the key hints.
// The rows and the notice share the body of the stable box: the notice is cut with a count of the
// lines left out, and the rows scroll around the cursor.
func (m model) termFormBox() string {
	f := m.termForm
	valueW := m.formValueW()
	rows := make([]string, len(f.rows))
	for i, r := range f.rows {
		label := theme.Muted.Render(fmt.Sprintf("%-*s", formLabelW, r.name))
		if i == f.cursor && !r.multi {
			in := r.in
			in.Width = valueW - 1
			rows[i] = theme.Accent.Render("▸ ") + label + in.View()
			continue
		}
		value := marquee(r.in.Value(), valueW, f.tick)
		if value == "" {
			value = theme.Dim.Render("-")
		}
		mark := "  "
		if i == f.cursor {
			mark = theme.Accent.Render("▸ ")
		}
		rows[i] = mark + label + value
	}
	body := m.stableRows()
	notice := f.noticeLines(m.stableWidth() - 2)
	if room := max(body-min(len(rows), 3)-1, 1); len(notice) > room {
		kept := notice[:room-1]
		notice = append(slices.Clone(kept), theme.Dim.Render(fmt.Sprintf("… %d more", len(notice)-len(kept))))
	}
	rowRoom := body
	if len(notice) > 0 {
		rowRoom -= len(notice) + 1
	}
	text := strings.Join(windowAround(rows, rowRoom, f.cursor), "\n")
	if len(notice) > 0 {
		text += "\n\n" + strings.Join(notice, "\n")
	}
	hint := theme.Accent.Render("tab") + theme.Dim.Render(": next field   ")
	if f.rows[f.cursor].multi {
		hint = theme.Accent.Render("enter") + theme.Dim.Render(": edit text   ") + hint
	}
	footer := theme.Accent.Render("ctrl+s") + theme.Dim.Render(": save   ") + hint + theme.Accent.Render("esc") + theme.Dim.Render(": cancel")
	return m.stableBox("Edit term: "+f.name, text, footer, theme.Mauve)
}

// noticeLines are the lines under the rows for the plan of the last save, while the fields still
// hold the assignments it was made from: the refusals, or the preview of a held plan.
func (f termForm) noticeLines(w int) []string {
	r := f.result
	if r == nil || !slices.Equal(r.assignments, f.assignments()) {
		return nil
	}
	var out []string
	add := func(style lipgloss.Style, head string, messages []string) {
		out = append(out, style.Render(head))
		for _, msg := range messages {
			for _, line := range strings.Split(wrapText(msg, w-2), "\n") {
				out = append(out, "  "+line)
			}
		}
	}
	switch {
	case r.plan.Refused():
		add(lipgloss.NewStyle().Foreground(theme.Red), "Refused, nothing written:", strings.Split(r.plan.RefusalText(), "\n"))
	case r.held():
		add(lipgloss.NewStyle().Foreground(theme.Yellow), "Changes in other registers; ctrl+s again writes anyway:", r.findings(true))
	}
	return out
}
