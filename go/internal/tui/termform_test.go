package tui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/glossarycmd"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// extPointing is the register of project ext with a term reference into the own register: Gamma
// (a draft there) becomes visible to ext when it is approved.
const extPointing = extRegister + `{"id":"e0f1","kind":"termref","target":"demo.trm.gamma#a003","reach":"term"}
`

// formRoot is a fixture root whose ext register points at the own draft Gamma.
func formRoot(t *testing.T) string {
	t.Helper()
	return fixture(t, ownRegister, map[string]string{"ext": extPointing})
}

// formOn opens the form on the own term of the root that the path of labels below the root names.
func formOn(t *testing.T, root string, path ...string) model {
	t.Helper()
	m := glossaryOn(t, root)
	m.root = root // the model of the test starts on a root that does not exist
	m = walkTo(t, m, path...)
	next, _ := press(m, "e")
	if next.overlay != overlayTermForm {
		t.Fatalf("e on %v opens overlay %v, want the form", path, next.overlay)
	}
	return next
}

// fill replaces the text of the field under the cursor.
func fill(m model, text string) model {
	m, _ = press(m, "ctrl+k", text)
	return m
}

// assertFormGolden is assertGolden for a model whose root is a temporary directory: the frame
// shows the fixed test root.
func assertFormGolden(t *testing.T, name string, m model) {
	t.Helper()
	m.root = testRoot
	assertGolden(t, name, m)
}

// editText replaces the summary or the description of the form, which the cursor stands on,
// through the text box.
func editText(t *testing.T, m model, text string) model {
	t.Helper()
	m, _ = press(m, "enter")
	if m.overlay != overlayText {
		t.Fatalf("enter on the description opens overlay %v, want the text box", m.overlay)
	}
	m.text.area.SetValue(text)
	if m, _ = press(m, "ctrl+s"); m.overlay != overlayTermForm {
		t.Fatalf("ctrl+s in the box: overlay %v, want the form", m.overlay)
	}
	return m
}

func register(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "register.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Criterion 1: summary and description changed in one save are one `set`: one replaced line that
// holds both, and nothing else in the register differs.
func TestTermFormSavesChangedFieldsAsOneSet(t *testing.T) {
	root := formRoot(t)
	before := register(t, root)
	m := formOn(t, root, "Hierarchy (all terms)", "Alpha")
	m = editText(t, m, "A new summary.")
	m, _ = press(m, "tab")
	m = editText(t, m, "A new description.")
	m, _ = press(m, "ctrl+s")
	if m.overlay != overlayNone || m.toast == nil || m.toast.title != "Written" {
		t.Fatalf("overlay %v, toast %+v: want the form closed and written", m.overlay, m.toast)
	}
	was, now := strings.SplitAfter(before, "\n"), strings.SplitAfter(register(t, root), "\n")
	if len(was) != len(now) {
		t.Fatalf("lines %d, want %d: one replaced line", len(now), len(was))
	}
	var changed []string
	for i := range was {
		if was[i] != now[i] {
			changed = append(changed, now[i])
		}
	}
	if len(changed) != 1 || !strings.Contains(changed[0], `"summary": "A new summary."`) || !strings.Contains(changed[0], `"description": "A new description."`) {
		t.Errorf("changed lines %q, want one line with both fields", changed)
	}
}

// Criterion 2: a save that breaks something in another register shows a preview that lists it and
// writes nothing; a second ctrl+s writes. Editing a field takes the preview away and holds nothing.
func TestTermFormHoldsAPlanThatBreaksAnotherRegister(t *testing.T) {
	root := formRoot(t)
	before := register(t, root)
	m := formOn(t, root, "Hierarchy (all terms)", "Gamma")
	m, _ = press(m, "tab", "tab") // summary, description, status
	m = fill(m, "approved")
	m, _ = press(m, "ctrl+s")
	if m.overlay != overlayTermForm || register(t, root) != before {
		t.Fatalf("overlay %v, register changed %v: the first ctrl+s holds the write", m.overlay, register(t, root) != before)
	}
	notice := strings.Join(m.termForm.noticeLines(200), "\n")
	if strings.Contains(notice, "not checked") {
		t.Errorf("the preview lists what was not checked, which is no breakage:\n%s", notice)
	}
	for _, want := range []string{"Changes in other registers", "dependent register ext", "reaches demo.trm.gamma#a003 once it is approved"} {
		if !strings.Contains(notice, want) || !strings.Contains(strings.Join(strings.Fields(m.View()), " "), strings.Fields(want)[0]) {
			t.Errorf("preview lacks %q:\n%s", want, notice)
		}
	}
	assertFormGolden(t, "glossary-form-preview", m)

	edited, _ := press(m, "x") // the held plan was made from other fields
	if lines := edited.termForm.noticeLines(80); len(lines) != 0 {
		t.Errorf("edited form still shows %q", lines)
	}
	if edited, _ = press(edited, "ctrl+s"); register(t, root) != before || edited.overlay != overlayTermForm {
		t.Error("the first ctrl+s after an edit must hold again (or refuse), not write")
	}

	m, _ = press(m, "ctrl+s")
	if m.toast == nil || !strings.Contains(m.toast.context, "not checked") {
		t.Errorf("the notice after the write lacks what was not checked: %+v", m.toast)
	}
	if got := strings.SplitAfter(register(t, root), "\n")[2]; m.overlay != overlayNone || !strings.Contains(got, `"name": "Gamma"`) || !strings.Contains(got, `"status": "approved"`) {
		t.Fatalf("second ctrl+s: overlay %v, Gamma line %s", m.overlay, got)
	}
}

// Criterion 3: a warning that concerns only the own register, here a summary of four sentences,
// writes at once and names the warning in the notice.
func TestTermFormWritesAtOnceWithAnOwnWarning(t *testing.T) {
	root := formRoot(t)
	before := register(t, root)
	m := formOn(t, root, "Hierarchy (all terms)", "Alpha")
	m = editText(t, m, "One. Two. Three. Four.")
	m, _ = press(m, "ctrl+s")
	if m.overlay != overlayNone || register(t, root) == before {
		t.Fatalf("overlay %v: want the write at once", m.overlay)
	}
	if m.toast == nil || m.toast.kind != toastWarn || !strings.Contains(m.toast.context, "summary has 4 sentences, more than 3") {
		t.Errorf("toast %+v does not name the warning", m.toast)
	}
}

// A refused plan stays in the form with its reasons and writes nothing.
func TestTermFormShowsRefusals(t *testing.T) {
	root := formRoot(t)
	before := register(t, root)
	m := formOn(t, root, "Hierarchy (all terms)", "Alpha")
	m = editText(t, m, "") // an empty summary is refused
	m, _ = press(m, "ctrl+s")
	if m.overlay != overlayTermForm || register(t, root) != before {
		t.Fatalf("overlay %v: a refusal keeps the form and writes nothing", m.overlay)
	}
	if view := m.View(); !strings.Contains(view, "Refused, nothing written") || !strings.Contains(view, "summary: required") {
		t.Errorf("view lacks the refusal:\n%s", view)
	}
}

// Criterion 4: the form has no name field, and a term of another register or the root opens no form.
func TestTermFormHasNoNameFieldAndOnlyOwnTerms(t *testing.T) {
	m := formOn(t, formRoot(t), "Hierarchy (all terms)", "Alpha")
	var names []string
	for _, r := range m.termForm.rows {
		names = append(names, r.name)
	}
	if slices.Contains(names, "name") {
		t.Errorf("fields %v offer the name", names)
	}
	if want := []string{"summary", "description", "status", "aliases", "language_neutral", "parents", "avoid", "references"}; !slices.Equal(names, want) {
		t.Errorf("fields %v, want %v", names, want)
	}
	base := walkTo(t, glossaryOn(t, formRoot(t)), "Extcol", "Brought")
	if m, _ = press(base, "e"); m.overlay != overlayNone || m.toast == nil || m.toast.title != "Read-only term" {
		t.Errorf("a foreign term: overlay %v, toast %+v", m.overlay, m.toast)
	}
	if m, _ = press(glossaryOn(t, formRoot(t)), "e"); m.overlay != overlayNone || m.toast == nil || m.toast.title != "Edit" {
		t.Errorf("the root node: overlay %v, toast %+v", m.overlay, m.toast)
	}
}

// Criterion 5: a value longer than its row scrolls while the row has no focus, so that every part
// of it comes into view, and stands still when it fits.
func TestMarqueeShowsEveryPartOfALongValue(t *testing.T) {
	const value = "alpha beta gamma delta epsilon zeta eta theta iota kappa"
	const w = 12
	steps := len(value) - w
	for tick := range steps + marqueeRest {
		offset := min(tick, steps)
		frame := marquee(value, w, tick)
		if n := len([]rune(frame)); n > w {
			t.Fatalf("tick %d: %q is %d cells, want at most %d", tick, frame, n, w)
		}
		if !strings.HasPrefix(value[offset:], strings.TrimSuffix(frame, "…")) {
			t.Errorf("tick %d: %q is no window of the value at offset %d", tick, frame, offset)
		}
	}
	if got := marquee(value, w, steps); got != value[steps:] {
		t.Errorf("the value ends %q, want %q", got, value[steps:])
	}
	if got := marquee(value, w, steps+marqueeRest); got != marquee(value, w, 0) {
		t.Errorf("after the rest the value starts over: %q", got)
	}
	if got := marquee("short", w, 7); got != "short" {
		t.Errorf("a value that fits is moved: %q", got)
	}
}

// The unfocused rows of the form scroll with the tick: the frame at tick 0 shows the start of a
// long summary, a later frame its end.
func TestTermFormScrollsUnfocusedRows(t *testing.T) {
	const long = "Starts here and goes on and on and on, and on, and on, then ends with a unique tail: ZEBRA."
	root := formRoot(t)
	m := formOn(t, root, "Hierarchy (all terms)", "Alpha")
	m = editText(t, m, long)
	m, _ = press(m, "tab") // the summary no longer has the focus
	if view := m.View(); !strings.Contains(view, "Starts here") || strings.Contains(view, "ZEBRA") {
		t.Errorf("tick 0 shows the start only:\n%s", view)
	}
	assertFormGolden(t, "glossary-form", m)
	for i := 0; i < len(long) && !strings.Contains(m.View(), "ZEBRA."); i++ {
		next, _ := m.Update(formTickMsg{m.termForm.seq})
		m = next.(model)
	}
	if view := m.View(); strings.Contains(view, "Starts here") || !strings.Contains(view, "ZEBRA.") {
		t.Errorf("the last frame shows the end:\n%s", view)
	}
	assertFormGolden(t, "glossary-form-scrolled", m)
	if next, cmd := m.Update(formTickMsg{m.termForm.seq + 1}); cmd != nil || next.(model).termForm.tick != m.termForm.tick {
		t.Error("the tick of another opening moved the form")
	}
}

// The test builds the CLI adapter once: its completers register in a process-wide table.
var cliApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	glossarycmd.Register(app)
	return app
})

// cliSet runs `okf glossary set <args> --json` against the root, as cmd/okf does, and returns the
// exit code and the bytes of the data field of the envelope.
func cliSet(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	parsed, err := cliApp().Parse(append([]string{"glossary", "set"}, append(args, "--json")...))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	code := envelope.Run("glossary set", func() (any, error) { return parsed.Handler(root, parsed.Args) })
	var doc struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("envelope %q: %v", out.String(), err)
	}
	return code, string(doc.Data)
}

func planBytes(t *testing.T, p *glossary.Plan) string {
	t.Helper()
	b, err := pyjson.Marshal(p.Obj())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Criterion 6: the plan the form builds is the plan of `okf glossary set --json --dry-run` for the
// same edit, byte for byte, a refusal and a plan with dependent findings included.
func TestTermFormPlanEqualsCLIPlan(t *testing.T) {
	const term = "demo.trm.gamma#a003"
	for _, c := range []struct {
		name    string
		edit    []string
		refused bool
	}{
		{"two fields", []string{"summary=Third letter, changed.", "description=Some words."}, false},
		{"dependent findings", []string{"status=approved"}, false},
		{"refusal", []string{"summary="}, true},
		{"refusal of a word", []string{"aliases=Alpha"}, true},
	} {
		root := formRoot(t)
		set, err := glossary.OpenAll(root)
		if err != nil {
			t.Fatal(err)
		}
		plan := set.PlanSet(term, c.edit, glossary.NewDependentCheck(root))
		code, data := cliSet(t, root, append([]string{term}, append(c.edit, "--dry-run")...)...)
		if got := planBytes(t, plan); got != data {
			t.Errorf("%s: TUI plan\n%s\nCLI plan\n%s", c.name, got, data)
		}
		if plan.Refused() != c.refused || (code != 0) != c.refused {
			t.Errorf("%s: refused %v, CLI exit %d, want refused %v", c.name, plan.Refused(), code, c.refused)
		}
	}
}

// Criterion 7: the same edit through the form and through the CLI leaves byte-equal register files.
func TestTermFormAndCLILeaveEqualRegisterFiles(t *testing.T) {
	const term = "demo.trm.gamma#a003"
	edit := []string{"summary=Third letter, changed.", "description=Some words.", "avoid=third, c"}
	viaForm, viaCLI := formRoot(t), formRoot(t)

	m := formOn(t, viaForm, "Hierarchy (all terms)", "Gamma")
	m = editText(t, m, "Third letter, changed.")
	m, _ = press(m, "tab")
	m = editText(t, m, "Some words.")
	m, _ = press(m, "tab", "tab", "tab", "tab", "tab")
	m = fill(m, "third, c")
	if !slices.Equal(m.termForm.assignments(), edit) {
		t.Fatalf("the form holds %q, want %q", m.termForm.assignments(), edit)
	}
	if m, _ = press(m, "ctrl+s"); m.overlay != overlayNone {
		t.Fatalf("overlay %v: the form did not write", m.overlay)
	}
	if code, data := cliSet(t, viaCLI, append([]string{term}, edit...)...); code != 0 || !strings.Contains(data, `"applied": true`) {
		t.Fatalf("CLI exit %d, data %s", code, data)
	}
	if a, b := register(t, viaForm), register(t, viaCLI); a != b {
		t.Errorf("register files differ:\n%s\n--- CLI\n%s", a, b)
	}
}

// The cards of every node, a term that stands under a collection reference among them, wrap and
// cut to their width: each line is exactly as wide as the pane and holds no newline, at any width.
func TestGlossaryCardLinesKeepThePaneWidth(t *testing.T) {
	m := glossaryOn(t, glossaryFixture(t, ownRegister))
	var open func(n *gnode)
	open = func(n *gnode) {
		m.gloss.open[n.key] = true
		for _, c := range n.children {
			open(c)
		}
	}
	open(m.gloss.root)
	m = m.reflowGlossary()
	for i := range m.gloss.rows {
		m.gloss.cursor = i
		for w := 10; w <= 120; w++ {
			for _, line := range m.glossaryCards(w, 30) {
				if strings.Contains(line, "\n") || lipgloss.Width(line) != w {
					t.Fatalf("node %q at width %d: line %q is %d cells wide", m.gloss.focused().label, w, line, lipgloss.Width(line))
				}
			}
		}
	}
}

// Leaving the glossary for the search screen, for example by a command of the command center while
// the query field of the view has the focus, takes the focus from that field.
func TestToSearchBlursTheGlossaryField(t *testing.T) {
	m := glossaryOn(t, glossaryFixture(t, ownRegister))
	m, _ = press(m, "/")
	if !m.gloss.input.Focused() {
		t.Fatal("the query field of the view has no focus after /")
	}
	if m = m.toSearch(); m.gloss.input.Focused() {
		t.Error("the field of the glossary view keeps the focus on the search screen")
	}
}

// The own register of the multi-line tests: Alpha has a description of three lines, one of them
// indented with a tab, which a one-line input would flatten.
const multiLine = "Line one.\nLine two.\n\tIndented."

const multiRegister = `{"id":"a001","kind":"term","name":"Alpha","summary":"First letter.","description":"Line one.\nLine two.\n\tIndented.","status":"approved"}
`

func descriptionOf(t *testing.T, root string) string {
	t.Helper()
	set, err := glossary.OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	return set.Own.ByID("a001")[0].Description
}

func multiForm(t *testing.T) (model, string) {
	t.Helper()
	root := fixture(t, multiRegister, map[string]string{"ext": extRegister})
	return formOn(t, root, "Hierarchy (all terms)", "Alpha"), root
}

// A multi-line description stays as it is when another field is saved.
func TestTermFormKeepsAMultiLineDescriptionWhenAnotherFieldChanges(t *testing.T) {
	m, root := multiForm(t)
	m = editText(t, m, "A new summary.")
	if got := m.termForm.assignments(); len(got) != 1 || !strings.HasPrefix(got[0], "summary=") {
		t.Fatalf("assignments %q: only the summary changed", got)
	}
	m, _ = press(m, "ctrl+s")
	if m.overlay != overlayNone || descriptionOf(t, root) != multiLine {
		t.Errorf("overlay %v, description %q, want %q", m.overlay, descriptionOf(t, root), multiLine)
	}
	if !strings.Contains(register(t, root), `"description": "Line one.\nLine two.\n\tIndented."`) {
		t.Errorf("the register line lost the breaks:\n%s", register(t, root))
	}
}

// The description opens in the text box with its line breaks, and an edit there reaches the register
// with them; esc in the box leaves the row as it was.
func TestTermFormEditsTheDescriptionInTheTextBox(t *testing.T) {
	m, root := multiForm(t)
	m, _ = press(m, "tab", "enter")
	if m.overlay != overlayText || m.text.area.Value() != strings.ReplaceAll(multiLine, "\t", "    ") { // the area shows a tab as spaces
		t.Fatalf("overlay %v, text %q: want the box on the description", m.overlay, m.text.area.Value())
	}
	m.text.area.SetValue("Changed one.\nChanged two.")
	if m, _ = press(m, "esc"); m.overlay != overlayTermForm || m.termForm.rows[1].text != multiLine || len(m.termForm.assignments()) != 0 {
		t.Fatalf("esc: overlay %v, row %q, assignments %q: the form comes back unchanged", m.overlay, m.termForm.rows[1].text, m.termForm.assignments())
	}
	m, _ = press(m, "enter", "ctrl+s") // opened and saved untouched: the tab stays a tab
	if m.termForm.rows[1].text != multiLine || len(m.termForm.assignments()) != 0 {
		t.Fatalf("untouched save: row %q, assignments %q", m.termForm.rows[1].text, m.termForm.assignments())
	}
	m = editText(t, m, "Changed one.\nChanged two.\nThree.")
	if !strings.Contains(m.View(), "Changed one.↵Changed two.↵") {
		t.Errorf("the row does not show the breaks as ↵:\n%s", m.View())
	}
	if m, _ = press(m, "ctrl+s"); m.overlay != overlayNone || descriptionOf(t, root) != "Changed one.\nChanged two.\nThree." {
		t.Errorf("overlay %v, description %q", m.overlay, descriptionOf(t, root))
	}
}

// The box that holds the rows and the notice fits a terminal of 80x24 even when the preview lists
// many breakages: the notice is cut with a count, the footer and the cursor row stay.
func TestTermFormBoxFitsASmallTerminal(t *testing.T) {
	m := formOn(t, formRoot(t), "Hierarchy (all terms)", "Gamma")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(model)
	m = editText(t, m, "A summary that changes.")
	plan := &glossary.Plan{}
	for i := range 30 {
		plan.Findings = append(plan.Findings, glossary.ImpactFinding{Message: "dependent register ext: entry " + strings.Repeat("x", i) + " breaks", Kind: glossary.FindingDependent})
	}
	m.termForm.result = &formResult{m.termForm.assignments(), plan}
	box := m.termFormBox()
	if h := lipgloss.Height(box); h > 22 {
		t.Errorf("box is %d lines high, want at most 22 of 24", h)
	}
	for _, want := range []string{"Edit term: Gamma", "summary", "more", "ctrl+s: save"} {
		if !strings.Contains(box, want) {
			t.Errorf("box lacks %q:\n%s", want, box)
		}
	}
}

// The scroll tick runs only while a row that scrolls overflows its column.
func TestTermFormTicksOnlyWhileARowOverflows(t *testing.T) {
	short := formOn(t, formRoot(t), "Hierarchy (all terms)", "Alpha")
	if short.termForm.ticking {
		t.Error("a form whose values fit schedules a tick")
	}
	long := strings.Repeat("long words ", 12)
	root := fixture(t, `{"id":"a001","kind":"term","name":"Alpha","summary":"First.","description":"`+long+`","status":"approved"}
`, map[string]string{"ext": extRegister})
	m := formOn(t, root, "Hierarchy (all terms)", "Alpha")
	if !m.termForm.ticking {
		t.Fatal("a long description schedules no tick")
	}
	next, cmd := m.Update(formTickMsg{m.termForm.seq})
	if m = next.(model); cmd == nil || m.termForm.tick != 1 {
		t.Errorf("tick %d, cmd %v: an overflowing row keeps the chain", m.termForm.tick, cmd)
	}
	m.termForm.rows[1].text = "short"
	m.termForm.rows[1].show()
	next, cmd = m.Update(formTickMsg{m.termForm.seq})
	if m = next.(model); cmd != nil || m.termForm.ticking {
		t.Errorf("cmd %v, ticking %v: the chain ends when nothing overflows", cmd, m.termForm.ticking)
	}
	if m, _ = press(m, "tab"); m.termForm.ticking {
		t.Error("stepping to a fitting row restarts the tick")
	}
}

// Approving a draft that no other register references breaks nothing: one ctrl+s writes, the form
// closes, and the notice says that the dependent registers were not checked. Nothing is held.
func TestTermFormApprovesAnUnreferencedDraftWithOneSave(t *testing.T) {
	root := glossaryFixture(t, ownRegister) // ext holds no reference to Gamma
	m := formOn(t, root, "Hierarchy (all terms)", "Gamma")
	m, _ = press(m, "tab", "tab") // summary, description, status
	m = fill(m, "approved")
	m, _ = press(m, "ctrl+s")
	if m.overlay != overlayNone || !strings.Contains(register(t, root), `"status": "approved"`) {
		t.Fatalf("overlay %v: one ctrl+s must write", m.overlay)
	}
	if m.toast == nil || !strings.Contains(m.toast.context, "not checked") {
		t.Errorf("toast %+v lacks \"not checked\"", m.toast)
	}
}

// A finding without a kind holds the write: the hold fails closed.
func TestTermFormHoldsAFindingWithoutAKind(t *testing.T) {
	plan := &glossary.Plan{Findings: []glossary.ImpactFinding{{Message: "no kind set"}}}
	r := &formResult{plan: plan}
	if !r.held() || len(r.findings(false)) != 0 {
		t.Errorf("held %v, notices %q: a finding of no kind must hold", r.held(), r.findings(false))
	}
}

// The form, the text box of the summary, the text box of the description and the dialogs of the
// glossary view have one width and one height, so that moving between them does not resize the box.
func TestFormEditorsAndDialogsShareOneBoxSize(t *testing.T) {
	root := formRoot(t)
	size := func(box string) [2]int { return [2]int{lipgloss.Width(box), lipgloss.Height(box)} }

	m := formOn(t, root, "Hierarchy (all terms)", "Alpha")
	want := size(m.termFormBox())
	assertFormGolden(t, "glossary-box-form", m)

	summary, _ := press(m, "enter") // the cursor stands on the summary
	if summary.overlay != overlayText || !strings.HasPrefix(summary.text.title, "Summary: ") {
		t.Fatalf("enter on the summary: overlay %v, title %q, want the text box", summary.overlay, summary.text.title)
	}
	if got := size(summary.textBox()); got != want {
		t.Errorf("summary editor %v, form %v", got, want)
	}
	assertFormGolden(t, "glossary-box-summary", summary)

	description, _ := press(m, "tab", "enter")
	if description.overlay != overlayText || !strings.HasPrefix(description.text.title, "Description: ") {
		t.Fatalf("enter on the description: overlay %v, title %q", description.overlay, description.text.title)
	}
	if got := size(description.textBox()); got != want {
		t.Errorf("description editor %v, form %v", got, want)
	}
	assertFormGolden(t, "glossary-box-description", description)

	dlg := walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Alpha")
	dlg, _ = press(dlg, "R")
	if got := size(dlg.glossaryDialogBox()); got != want {
		t.Errorf("rename dialog (name) %v, form %v", got, want)
	}
	dlg, _ = press(typeName(dlg, "Zed"), "enter")
	if got := size(dlg.glossaryDialogBox()); dlg.gdlg.stage != stageReview || got != want {
		t.Errorf("rename dialog (review, stage %v) %v, form %v", dlg.gdlg.stage, got, want)
	}
	rm, _ := press(walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Alpha"), "D")
	if got := size(rm.glossaryDialogBox()); got != want {
		t.Errorf("remove dialog %v, form %v", got, want)
	}
}

// Whatever the terminal and whatever the term, moving between the form, both editors and the
// dialogs keeps both the width and the height of the box: a long name or summary does not wrap the
// title or a row, a short form is padded, and the box stays inside the terminal.
func TestFormEditorsAndDialogsKeepOneBoxSizeAtEverySize(t *testing.T) {
	long := strings.Repeat("longname", 20)
	own := ownRegister + `{"id":"b001","kind":"term","name":"` + long + `","summary":"` + strings.Repeat("A very long summary. ", 12) + `","status":"approved"}` + "\n"
	root := glossaryFixture(t, own)
	for _, sz := range [][2]int{{130, 38}, {100, 30}, {80, 24}, {60, 20}} {
		for _, name := range []string{"Alpha", long} {
			next, _ := dialogOn(t, root).Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			base := walkTo(t, next.(model), "Hierarchy (all terms)", name)
			form, _ := press(base, "e")
			sum, _ := press(form, "enter")
			desc, _ := press(form, "tab", "enter")
			ren, _ := press(base, "R")
			review, _ := press(typeName(ren, "Zed"), "enter")
			rm, _ := press(base, "D")
			boxes := map[string]string{
				"form": form.termFormBox(), "summary editor": sum.textBox(), "description editor": desc.textBox(),
				"rename name": ren.glossaryDialogBox(), "rename review": review.glossaryDialogBox(), "remove": rm.glossaryDialogBox(),
			}
			want := [2]int{lipgloss.Width(boxes["form"]), lipgloss.Height(boxes["form"])}
			for what, box := range boxes {
				if got := [2]int{lipgloss.Width(box), lipgloss.Height(box)}; got != want {
					t.Errorf("%dx%d %.12s…: %s is %v (width, height), the form %v", sz[0], sz[1], name, what, got, want)
				}
			}
			if want[0] > sz[0] || want[1] > sz[1]-4 {
				t.Errorf("%dx%d: the box %v does not fit the terminal", sz[0], sz[1], want)
			}
		}
	}
}

// A value longer than the value column scrolls inside the field under the cursor: the end the
// author types stays visible.
func TestTermFormShowsTheEndOfALongValue(t *testing.T) {
	m := formOn(t, formRoot(t), "Hierarchy (all terms)", "Alpha")
	m, _ = press(m, "tab", "tab", "tab", "tab", "tab", "tab") // avoid
	if m.termForm.rows[m.termForm.cursor].name != "avoid" {
		t.Fatalf("cursor on %q, want avoid", m.termForm.rows[m.termForm.cursor].name)
	}
	m = fill(m, strings.Repeat("word, ", 40)+"ENDMARK")
	if box := m.termFormBox(); !strings.Contains(box, "ENDMARK") {
		t.Errorf("the end of the value is not visible:\n%s", box)
	}
}
