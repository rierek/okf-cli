// The term form: overlayTermForm edits the fields of an own term of the glossary view. It is an
// adapter on the core: ctrl+s sends the fields the author changed as one `set`, through
// Set.PlanSet and Plan.Apply, the same two calls `okf glossary set` makes. The form has no write
// path of its own and no name field: a name changes only through rename.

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

// formRow is one field of the form: the input holds the text, was the text as the form opened.
type formRow struct {
	name string
	in   textinput.Model
	was  string
}

// formResult is the plan of one save, made from the assignments. dependent are the findings of the
// dependent check: what the change does in other registers. A plan without refusal and with such
// findings is held: the next ctrl+s with the same assignments writes it.
type formResult struct {
	assignments []string
	plan        *glossary.Plan
	dependent   []glossary.ImpactFinding
}

func (r *formResult) held() bool { return !r.plan.Refused() && len(r.dependent) > 0 }

// termForm is the state of overlayTermForm. seq numbers the opening, so the scroll tick of a
// closed form does not drive the next one.
type termForm struct {
	term   string // the handle#id of the term, the query of the plan
	name   string
	rows   []formRow
	cursor int
	tick   int
	seq    int
	result *formResult
}

// formTickMsg moves the scroll of the rows that do not have the focus one step.
type formTickMsg struct{ seq int }

const (
	formTickEvery = 500 * time.Millisecond
	formLabelW    = 17 // the longest field name, language_neutral, and a space
	marqueeRest   = 4  // ticks a scrolled value rests at its end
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
		in := textinput.New()
		in.Prompt, in.CharLimit = "", 0
		in.SetValue(field.Value)
		in.CursorStart()
		f.rows = append(f.rows, formRow{name: field.Name, in: in, was: in.Value()})
	}
	focus := f.rows[0].in.Focus()
	m.overlay, m.termForm = overlayTermForm, f
	return m, tea.Batch(focus, formTick(f.seq))
}

// assignments are the fields whose text the author changed, as the arguments of `set`.
func (f termForm) assignments() []string {
	var out []string
	for _, r := range f.rows {
		if r.in.Value() != r.was {
			out = append(out, r.name+"="+r.in.Value())
		}
	}
	return out
}

// planEdit is the plan of a form save: the core plans `set` of the assignments with the dependent
// check, as the CLI does. dependent are the findings of that check; the other findings of the
// plan concern the own register.
func planEdit(root string, set *glossary.Set, term string, assignments []string) (plan *glossary.Plan, dependent []glossary.ImpactFinding) {
	check := glossary.NewDependentCheck(root)
	plan = set.PlanSet(term, assignments, func(p *glossary.Plan) []glossary.ImpactFinding {
		dependent = check(p)
		return dependent
	})
	return plan, dependent
}

// keyTermForm handles a key while the form is open (full capture): ctrl+s saves, esc closes, tab
// and enter step to the next field, shift+tab to the previous one; every other key goes to the
// field under the cursor.
func (m model) keyTermForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := m.termForm
	switch {
	case keybind.Matches(msg, keys.TextSave):
		return m.saveTermForm()
	case keybind.Matches(msg, keys.Back):
		m.overlay, m.termForm = overlayNone, termForm{seq: f.seq}
		return m, nil
	case keybind.Matches(msg, keys.FocusIn), keybind.Matches(msg, keys.Run):
		return m.stepForm(1)
	case keybind.Matches(msg, keys.FocusOut):
		return m.stepForm(-1)
	}
	rows := slices.Clone(f.rows) // the model is copied by value: do not write into the shared slice
	var cmd tea.Cmd
	rows[f.cursor].in, cmd = rows[f.cursor].in.Update(msg)
	m.termForm.rows = rows
	return m, cmd
}

// stepForm moves the cursor to the next or previous field, wrapping at both ends.
func (m model) stepForm(delta int) (tea.Model, tea.Cmd) {
	f := &m.termForm
	rows := slices.Clone(f.rows)
	rows[f.cursor].in.Blur()
	f.cursor = (f.cursor + delta + len(rows)) % len(rows)
	cmd := rows[f.cursor].in.Focus()
	f.rows = rows
	return m, cmd
}

// saveTermForm is ctrl+s: it plans the changed fields as one `set`. A refused plan stays in the
// form. A plan that breaks something in another register is held, with its preview in the form,
// until a second ctrl+s with the same fields; any other plan is written at once.
func (m model) saveTermForm() (tea.Model, tea.Cmd) {
	f := m.termForm
	assignments := f.assignments()
	if len(assignments) == 0 {
		return m.showToast(toastInfo, "Nothing changed", "Change a field first.", false)
	}
	if r := f.result; r != nil && r.held() && slices.Equal(r.assignments, assignments) {
		return m.writeTermForm(r)
	}
	plan, dependent := planEdit(m.root, m.gloss.set, f.term, assignments)
	r := &formResult{assignments, plan, dependent}
	m.termForm.result = r
	switch {
	case plan.Refused() || r.held():
		return m, nil
	case len(plan.Changes) == 0:
		return m.showToast(toastInfo, "No change", "The register already holds these values.", false)
	}
	return m.writeTermForm(r)
}

// writeTermForm applies the plan, closes the form and shows the register again. A warning that
// concerns only the own register becomes the notice of the write.
func (m model) writeTermForm(r *formResult) (tea.Model, tea.Cmd) {
	if err := r.plan.Apply(m.root); err != nil {
		return m.showToast(toastError, "Not written", err.Error(), true)
	}
	var notices []string
	for _, finding := range r.plan.Findings[:len(r.plan.Findings)-len(r.dependent)] {
		if !finding.Blocks {
			notices = append(notices, finding.Message)
		}
	}
	name := m.termForm.name
	m.overlay, m.termForm = overlayNone, termForm{seq: m.termForm.seq}
	set, err := glossary.OpenAll(m.root)
	if err != nil {
		return m.showToast(toastError, "Glossary not read", err.Error(), true)
	}
	m = m.showGlossary(set)
	if len(notices) > 0 {
		return m.showToast(toastWarn, "Written with a warning", strings.Join(notices, "\n"), true)
	}
	return m.showToast(toastInfo, "Written", name+" changed", false)
}

// handleFormTick advances the scroll of the unfocused rows and schedules the next step.
func (m model) handleFormTick(msg formTickMsg) (tea.Model, tea.Cmd) {
	if m.overlay != overlayTermForm || msg.seq != m.termForm.seq {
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

// termFormWidth is the outer width of the form box.
func (m model) termFormWidth() int { return clampModalWidth(88, m.width) }

// termFormBox is the form overlay: a row per field, the plan's refusals or preview, the key hints.
func (m model) termFormBox() string {
	f := m.termForm
	width := m.termFormWidth()
	valueW := max(width-2-formLabelW-2, 8) // box padding, label, cursor mark
	rows := make([]string, len(f.rows))
	for i, r := range f.rows {
		label := theme.Muted.Render(fmt.Sprintf("%-*s", formLabelW, r.name))
		if i == f.cursor {
			in := r.in
			in.Width = valueW - 1
			rows[i] = theme.Accent.Render("▸ ") + label + in.View()
			continue
		}
		value := marquee(r.in.Value(), valueW, f.tick)
		if value == "" {
			value = theme.Dim.Render("-")
		}
		rows[i] = "  " + label + value
	}
	_, h := m.size()
	body := strings.Join(windowAround(rows, max(h-14, 3), f.cursor), "\n")
	if lines := f.noticeLines(width - 2); len(lines) > 0 {
		body += "\n\n" + strings.Join(lines, "\n")
	}
	footer := theme.Accent.Render("ctrl+s") + theme.Dim.Render(": save   ") +
		theme.Accent.Render("tab") + theme.Dim.Render(": next field   ") +
		theme.Accent.Render("esc") + theme.Dim.Render(": cancel")
	return modalBox(theme.Header.Render("Edit term: "+f.name)+"\n"+body+"\n"+footer, width, theme.Mauve)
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
		messages := make([]string, len(r.dependent))
		for i, d := range r.dependent {
			messages[i] = d.Message
		}
		add(lipgloss.NewStyle().Foreground(theme.Yellow), "Breaks in other registers; ctrl+s again writes anyway:", messages)
	}
	return out
}
