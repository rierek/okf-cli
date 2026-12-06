package tui

import (
	"bytes"
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/glossary"
	"github.com/rierek/okf-cli/go/internal/glossarycmd"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
)

// extPointing is the register of project ext with a term reference into the own register: Gamma
// (a draft there) becomes visible to ext when it is approved.
const extPointing = extRegister + `{"id":"e0f1","kind":"termref","target":"demo.trm.gamma#a003","reach":"term"}
`

// editRoot is a fixture root whose ext register points at the own draft Gamma.
func editRoot(t *testing.T) string {
	t.Helper()
	return fixture(t, ownRegister, map[string]string{"ext": extPointing})
}

// termOn is the glossary view on root with the cursor on the own term name.
func termOn(t *testing.T, root, name string) model {
	t.Helper()
	m := glossaryOn(t, root)
	m.root, m.roots = root, []string{root} // the model of the test starts on a root that does not exist
	return walkTo(t, m, "Hierarchy (all terms)", name)
}

// settleWrite runs the commands cmd stands for and feeds the answer of the register write back to
// Update; other answers (toast timers) are dropped. Without a write it returns m after a second.
func settleWrite(m model, cmd tea.Cmd) model {
	msgs := make(chan tea.Msg, 16)
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		go func() {
			msg := c()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, b := range batch {
					run(b)
				}
			} else {
				msgs <- msg
			}
		}()
	}
	run(cmd)
	for {
		select {
		case msg := <-msgs:
			if _, ok := msg.(registerWrittenMsg); ok {
				next, _ := m.Update(msg)
				return next.(model)
			}
		case <-time.After(time.Second):
			return m
		}
	}
}

// pressWrite presses the keys and feeds the answer of the write the last key starts.
func pressWrite(m model, names ...string) model {
	m, cmd := press(m, names...)
	return settleWrite(m, cmd)
}

// editText opens the text box with key k, puts text into it and saves.
func editText(t *testing.T, m model, k, text string) model {
	t.Helper()
	m, _ = press(m, k)
	if m.overlay != overlayText {
		t.Fatalf("%s opens overlay %v, want the text box", k, m.overlay)
	}
	m.text.area.SetValue(text)
	return pressWrite(m, "enter")
}

func register(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "register.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// changedLines are the lines of after that differ from before, which have as many lines.
func changedLines(t *testing.T, before, after string) []string {
	t.Helper()
	was, now := strings.SplitAfter(before, "\n"), strings.SplitAfter(after, "\n")
	if len(was) != len(now) {
		t.Fatalf("lines %d, want %d: one replaced line", len(now), len(was))
	}
	var out []string
	for i := range was {
		if was[i] != now[i] {
			out = append(out, now[i])
		}
	}
	return out
}

// Criterion 5: each field saves at once in its card as one `set` with that field: the status and
// language-neutral through the value menu, the summary and the description through the text box.
func TestCardKeysSaveEachFieldAtOnce(t *testing.T) {
	for _, c := range []struct {
		name, want string
		edit       func(model) model
	}{
		{"status", `"status": "approved"`, func(m model) model { return pressWrite(m, "s", "down", "enter") }},
		{"language-neutral", `"language_neutral": true`, func(m model) model { return pressWrite(m, "n", "up", "enter") }},
		{"summary", `"summary": "A new summary."`, func(m model) model { return editText(t, m, "c", "A new summary.") }},
		{"description", `"description": "A new description."`, func(m model) model { return editText(t, m, "d", "A new description.") }},
	} {
		root, term := editRoot(t), "Alpha"
		if c.name == "status" { // only a draft takes a status, and no other register references this one
			root, term = glossaryFixture(t, ownRegister), "Gamma"
		}
		before := register(t, root)
		m := c.edit(termOn(t, root, term))
		if m.overlay != overlayNone || m.toast == nil || m.toast.title != "Written" { // what was not checked is no warning
			t.Fatalf("%s: overlay %v, toast %+v, want written at once", c.name, m.overlay, m.toast)
		}
		if got := changedLines(t, before, register(t, root)); len(got) != 1 || !strings.Contains(got[0], c.want) {
			t.Errorf("%s: changed lines %q, want one with %s", c.name, got, c.want)
		}
	}
}

// The status menu of a draft term offers the current value and the one `set` takes: draft or
// approved. It opens on the current value; esc, or enter on the current value, closes it with no
// plan, no toast and no write.
func TestValueMenuWritesNothingWithoutAChange(t *testing.T) {
	root := editRoot(t)
	before := register(t, root)
	want := []string{"draft", "approved"}
	m, _ := press(termOn(t, root, "Gamma"), "s")
	if m.overlay != overlayValueMenu || strings.Join(m.vmenu.options, ",") != strings.Join(want, ",") || m.vmenu.options[m.vmenu.cursor] != want[0] {
		t.Fatalf("overlay %v, options %q, cursor %d: want %q on the current value", m.overlay, m.vmenu.options, m.vmenu.cursor, want)
	}
	assertGolden(t, "glossary-card-status-menu", withTestRoot(m))
	for _, keys := range [][]string{{"esc"}, {"enter"}} {
		next, _ := press(m, keys...)
		if next.overlay != overlayNone || next.toast != nil || register(t, root) != before {
			t.Errorf("%v: overlay %v, toast %+v, register changed %v", keys, next.overlay, next.toast, register(t, root) != before)
		}
	}
}

// An approved term has no status to move to: s is unbound, and its Status card shows neither the
// key nor the dropdown arrow. A draft term keeps both. The help overlay still lists the key.
func TestApprovedTermHasNoStatusKey(t *testing.T) {
	root := editRoot(t)
	for _, c := range []struct {
		term  string
		bound bool
	}{{"Alpha", false}, {"Gamma", true}} {
		m := termOn(t, root, c.term)
		if next, _ := press(m, "s"); (next.overlay == overlayValueMenu) != c.bound {
			t.Errorf("%s: s opens overlay %v, bound %v", c.term, next.overlay, c.bound)
		}
		lines := m.glossaryCards(100, 40)
		top := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(ansi.Strip(l), "─ Status ") })
		if top < 0 {
			t.Fatalf("%s: no Status card", c.term)
		}
		var card string
		for _, l := range lines[top : top+3] {
			card += cellOf(l, lines[top], "Status")
		}
		if shown := strings.Contains(card, "(s)") && strings.Contains(card, "▾"); shown != c.bound || strings.Contains(card, "(s)") != strings.Contains(card, "▾") {
			t.Errorf("%s: Status card shows key and arrow %v, want %v:\n%s", c.term, shown, c.bound, card)
		}
	}
	var listed []string
	for _, e := range helpEntries(screenGlossary) {
		if e.group == "Cards" {
			listed = append(listed, e.key)
		}
	}
	for _, k := range []string{"s", "n", "c", "d", "i", "x", "p", "o", "u"} {
		if !slices.Contains(listed, k) {
			t.Errorf("the help overlay does not list %s: %q", k, listed)
		}
	}
}

// A save after the register changed on disk writes nothing and reads the register again, so the
// next save plans on the disk and writes.
func TestCardSaveAfterADriftReadsTheRegisterAgain(t *testing.T) {
	root := editRoot(t)
	m := termOn(t, root, "Alpha")
	if code, _ := cliGlossary(t, root, "set", "demo.trm.alpha#a001", "description=Changed elsewhere."); code != 0 {
		t.Fatal("the outside change failed")
	}
	m = editText(t, m, "c", "Planned on the old register.")
	if m.toast == nil || m.toast.title != "Not written" || strings.Contains(register(t, root), "Planned on the old") {
		t.Fatalf("toast %+v: a drift writes nothing", m.toast)
	}
	m = editText(t, m, "c", "Planned on the disk.")
	if reg := register(t, root); m.toast == nil || m.toast.title != "Written" || !strings.Contains(reg, "Planned on the disk.") || !strings.Contains(reg, "Changed elsewhere.") {
		t.Errorf("toast %+v, register:\n%s", m.toast, reg)
	}
}

// A save that takes the term out of the query keeps the cursor on its row.
func TestCardSaveKeepsTheCursorRow(t *testing.T) {
	root := editRoot(t)
	m := termOn(t, root, "Alpha")
	m.gloss.f.query = "letter" // Alpha, Beta, Gamma: "First letter." and so on
	m = m.rebuildGlossary()
	was := m.gloss.cursor
	if m.gloss.focused() == nil || m.gloss.focused().label != "Alpha" {
		t.Fatalf("cursor on %v, want Alpha", m.gloss.focused())
	}
	m = editText(t, m, "c", "No match any more.")
	if m.toast == nil || m.toast.title != "Written" || m.gloss.cursor != min(was, len(m.gloss.rows)-1) {
		t.Errorf("toast %+v, cursor %d of %d rows, want row %d", m.toast, m.gloss.cursor, len(m.gloss.rows), was)
	}
	for _, r := range m.gloss.rows {
		if r.n.label == "Alpha" {
			t.Error("Alpha still matches the query")
		}
	}
}

// withTestRoot shows the fixed test root in the frame of a model on a temporary root.
func withTestRoot(m model) model {
	m.root, m.roots = testRoot, []string{testRoot}
	return m
}

// Criterion 2: a save that breaks something in another register waits in a confirmation box that
// lists the breakage; esc discards it, enter writes.
func TestCardSaveThatBreaksAnotherRegisterAsksFirst(t *testing.T) {
	root := editRoot(t)
	before := register(t, root)
	m := pressWrite(termOn(t, root, "Gamma"), "s", "down", "enter") // draft to approved
	if m.overlay != overlayFieldConfirm || register(t, root) != before {
		t.Fatalf("overlay %v, register changed %v: want the confirmation box", m.overlay, register(t, root) != before)
	}
	box := strings.Join(strings.Fields(ansi.Strip(m.fieldConfirmBox())), " ")
	for _, want := range []string{"Changes in other registers", "dependent register ext", "enter/y write anyway", "esc/n discard"} {
		if !strings.Contains(box, want) {
			t.Errorf("box lacks %q:\n%s", want, box)
		}
	}
	if strings.Contains(box, "not checked") {
		t.Errorf("the box lists what was not checked, which is no breakage:\n%s", box)
	}
	assertGolden(t, "glossary-card-confirm", withTestRoot(m))

	if esc, _ := press(m, "esc"); esc.overlay != overlayNone || register(t, root) != before {
		t.Errorf("esc: overlay %v, register changed %v", esc.overlay, register(t, root) != before)
	}
	m = pressWrite(m, "enter")
	if got := changedLines(t, before, register(t, root)); m.overlay != overlayNone || len(got) != 1 || !strings.Contains(got[0], `"status": "approved"`) {
		t.Fatalf("enter: overlay %v, changed %q", m.overlay, got)
	}
}

// Criterion 3: a warning that concerns only the own register, here a summary of four sentences,
// writes at once and names the warning in the notice.
func TestCardSaveWritesAtOnceWithAnOwnWarning(t *testing.T) {
	root := editRoot(t)
	before := register(t, root)
	m := editText(t, termOn(t, root, "Alpha"), "c", "One. Two. Three. Four.")
	if m.overlay != overlayNone || register(t, root) == before {
		t.Fatalf("overlay %v: want the write at once", m.overlay)
	}
	if m.toast == nil || m.toast.kind != toastWarn || !strings.Contains(m.toast.context, "summary has 4 sentences, more than 3") {
		t.Errorf("toast %+v does not name the warning", m.toast)
	}
}

// A refused plan writes nothing and names the refusal.
func TestCardSaveShowsARefusal(t *testing.T) {
	root := editRoot(t)
	before := register(t, root)
	m := editText(t, termOn(t, root, "Alpha"), "c", "") // an empty summary is refused
	if register(t, root) != before || m.toast == nil || m.toast.kind != toastError || !strings.Contains(m.toast.context, "summary: required") {
		t.Errorf("register changed %v, toast %+v", register(t, root) != before, m.toast)
	}
}

// A finding without a kind holds the write: the hold fails closed.
func TestCardSaveHoldsAFindingWithoutAKind(t *testing.T) {
	r := &fieldPlan{plans: []*glossary.Plan{{Findings: []glossary.ImpactFinding{{Message: "no kind set"}}}}}
	if !r.held() || len(r.findings(false)) != 0 {
		t.Errorf("held %v, notices %q: a finding of no kind must hold", r.held(), r.findings(false))
	}
}

// Criterion 4 and the lock: only an own term has card keys; a foreign term, a collection and
// the root take none and show none in a frame; the footer offers them on an own term only, and no
// key renames. (The text cards with c and d sit below the pane at this size: TestCardKeysSitInTheirFrame.)
func TestCardKeysOnlyOnOwnTerms(t *testing.T) {
	root := editRoot(t)
	own := termOn(t, root, "Gamma")
	foreign := walkTo(t, glossaryOn(t, root), "Extcol", "Brought")
	collection := walkTo(t, glossaryOn(t, root), "Basics")
	for name, m := range map[string]model{"foreign term": foreign, "collection": collection, "root": glossaryOn(t, root)} {
		for _, k := range []string{"s", "n", "c", "d"} {
			if next, _ := press(m, k); next.overlay != overlayNone {
				t.Errorf("%s: %s opens overlay %v", name, k, next.overlay)
			}
		}
		if v := ansi.Strip(m.View()); strings.Contains(v, "(s)") || strings.Contains(v, "(n)") {
			t.Errorf("%s shows a card key or arrow:\n%s", name, v)
		}
	}
	v := ansi.Strip(own.View())
	for _, want := range []string{"(s)", "(n)"} {
		if !strings.Contains(v, want) {
			t.Errorf("own term lacks %q:\n%s", want, v)
		}
	}
	// the card keys stand in the frames only
	_, foot, _ := own.chrome(goldenWidth, goldenHeight)
	hints := strings.ReplaceAll(ansi.Strip(foot), "\u00a0", " ") // the footer joins key and help with a no-break space
	for _, k := range []string{"s status", "n language", "c summary", "d description", "i aliases", "x avoid", "p parents", "o collections", "u references", "e edit"} {
		if strings.Contains(hints, k) {
			t.Errorf("the footer offers the card key %q:\n%s", k, foot)
		}
	}
	if next, _ := press(own, "e"); next.overlay != overlayNone {
		t.Errorf("e opens overlay %v", next.overlay)
	}
}

// R5: a card of fixed height (Status, Language-neutral) has its key in the bottom border, a card
// whose height follows its content (Summary, Description) in the top border; there is no card Part of.
func TestCardKeysSitInTheirFrame(t *testing.T) {
	m := termOn(t, editRoot(t), "Gamma") // a draft: its Status card has a key
	for _, w := range []int{100, 60} {   // side by side, and stacked below cardStackW
		lines := m.glossaryCards(w, 40)
		for _, c := range []struct{ label, key string }{{"Status", "(s)"}, {"Language-neutral", "(n)"}, {"Summary", "(c)"}, {"Description", "(d)"}} {
			top := -1
			for i, l := range lines {
				if strings.Contains(ansi.Strip(l), "─ "+c.label+" ") {
					top = i
					break
				}
			}
			if top < 0 {
				t.Fatalf("width %d: no card %s", w, c.label)
			}
			at := top
			if c.label == "Status" || c.label == "Language-neutral" {
				at = top + 2
			}
			if !strings.Contains(cellOf(lines[at], lines[top], c.label), c.key) {
				t.Errorf("width %d: %s key %s not on line %d:\n%s", w, c.label, c.key, at, ansi.Strip(strings.Join(lines, "\n")))
			}
		}
		for _, l := range lines {
			if s := ansi.Strip(l); strings.Contains(s, "Part of") {
				t.Errorf("width %d: a card Part of shows: %q", w, s)
			}
		}
	}
}

// cellOf is the part of line under the card whose top border on top holds label: the columns from
// that label's corner to the next corner.
func cellOf(line, top, label string) string {
	t, l := []rune(ansi.Strip(top)), []rune(ansi.Strip(line))
	at := strings.Index(string(t), "─ "+label)
	start := len([]rune(string(t)[:at])) - 1
	end := start + 1
	for end < len(t) && t[end] != '╮' {
		end++
	}
	return string(l[start:min(end+1, len(l))])
}

func TestBoxBordersCarryTheHotkeyAtExactWidth(t *testing.T) {
	frame := cardFrame()
	for w := 8; w <= 40; w++ { // panelBox is at least 8 cells wide
		bot, top := boxBottomBorder("s", w, frame), boxTopBorderHotkey("Summary", "c", w, frame)
		if lipgloss.Width(bot) != w || lipgloss.Width(top) != w {
			t.Fatalf("width %d: bottom %d, top %d cells", w, lipgloss.Width(bot), lipgloss.Width(top))
		}
		if fits := w >= 2+5+3+1; strings.Contains(ansi.Strip(bot), "(s)") != fits {
			t.Errorf("width %d: bottom %q, badge expected %v", w, ansi.Strip(bot), fits)
		}
		if fits := w >= 2+2+7+1+5+3+1; strings.Contains(ansi.Strip(top), "(c)") != fits {
			t.Errorf("width %d: top %q, badge expected %v", w, ansi.Strip(top), fits)
		}
	}
	if got := ansi.Strip(boxBottomBorder("s", 14, frame)); got != "╰──── (s) ───╯" {
		t.Errorf("bottom %q", got)
	}
	if got := ansi.Strip(boxTopBorderHotkey("Summary", "c", 24, frame)); got != "╭─ Summary ──── (c) ───╮" {
		t.Errorf("top %q", got)
	}
}

// The own register of the multi-line tests: Alpha has a description of three lines, one of them
// indented with a tab.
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

// The description opens in the text box with its line breaks; saving it untouched writes nothing
// (the tab the area shows as spaces stays a tab), esc writes nothing, an edit reaches the register
// with its breaks.
func TestDescriptionCardEditsTheTextWithItsBreaks(t *testing.T) {
	root := fixture(t, multiRegister, map[string]string{"ext": extRegister})
	before := register(t, root)
	m, _ := press(termOn(t, root, "Alpha"), "d")
	if m.overlay != overlayText || m.text.area.Value() != strings.ReplaceAll(multiLine, "\t", "    ") {
		t.Fatalf("overlay %v, text %q: want the box on the description", m.overlay, m.text.area.Value())
	}
	if esc, _ := press(m, "esc"); esc.overlay != overlayNone || register(t, root) != before {
		t.Errorf("esc: overlay %v, register changed", esc.overlay)
	}
	if same, _ := press(m, "enter"); same.overlay != overlayNone || register(t, root) != before {
		t.Errorf("untouched save: overlay %v, register changed", same.overlay)
	}
	m.text.area.SetValue("Changed one.\nChanged two.")
	if m = pressWrite(m, "enter"); descriptionOf(t, root) != "Changed one.\nChanged two." {
		t.Errorf("description %q", descriptionOf(t, root))
	}
}

// The text boxes of the summary and the description and the dialogs of the glossary view have one
// width and one height at every terminal size, so that moving between them does not resize the box.
func TestEditorsAndDialogsKeepOneBoxSize(t *testing.T) {
	long := strings.Repeat("longname", 20)
	own := ownRegister + `{"id":"b001","kind":"term","name":"` + long + `","summary":"` + strings.Repeat("A very long summary. ", 12) + `","status":"approved"}` + "\n"
	root := glossaryFixture(t, own)
	for _, sz := range [][2]int{{130, 38}, {100, 30}, {80, 24}, {60, 20}} {
		for _, name := range []string{"Alpha", long} {
			next, _ := dialogOn(t, root).Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			base := walkTo(t, next.(model), "Hierarchy (all terms)", name)
			sum, _ := press(base, "c")
			desc, _ := press(base, "d")
			ren, _ := press(base, "R")
			review, _ := press(typeName(ren, "Zed"), "enter")
			rm, _ := press(base, "D")
			boxes := map[string]string{
				"description editor": desc.textBox(), "rename name": ren.glossaryDialogBox(),
				"rename review": review.glossaryDialogBox(), "remove": rm.glossaryDialogBox(),
			}
			want := [2]int{lipgloss.Width(sum.textBox()), lipgloss.Height(sum.textBox())}
			for what, box := range boxes {
				if got := [2]int{lipgloss.Width(box), lipgloss.Height(box)}; got != want {
					t.Errorf("%dx%d %.12s…: %s is %v (width, height), the summary editor %v", sz[0], sz[1], name, what, got, want)
				}
			}
			if want[0] > sz[0] || want[1] > sz[1]-4 {
				t.Errorf("%dx%d: the box %v does not fit the terminal", sz[0], sz[1], want)
			}
		}
	}
	m := termOn(t, editRoot(t), "Alpha")
	sum, _ := press(m, "c")
	assertGolden(t, "glossary-box-summary", withTestRoot(sum))
	desc, _ := press(m, "d")
	assertGolden(t, "glossary-box-description", withTestRoot(desc))
}

// The test builds the CLI adapter once: its completers register in a process-wide table.
var cliApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	glossarycmd.Register(app)
	return app
})

// cliGlossary runs `okf glossary <verb> <args> --json` against the root, as cmd/okf does, and
// returns the exit code and the bytes of the data field of the envelope.
func cliGlossary(t *testing.T, root, verb string, args ...string) (int, string) {
	t.Helper()
	parsed, err := cliApp().Parse(append([]string{"glossary", verb}, append(args, "--json")...))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	code := envelope.Run("glossary "+verb, func() (any, error) { return parsed.Handler(root, parsed.Args) })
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

// cardEdits are the card fields with one edit each, as the card makes it and as `set` takes it; a
// multi-value field takes several values, one per line of its line editor.
var cardEdits = []struct {
	field, value string
	keys         []string // the keys of the edit in the card; a text field types text (or value) in the box
	text         string
}{
	{"status", "approved", []string{"s", "down", "enter"}, ""},
	{"language_neutral", "true", []string{"n", "up", "enter"}, ""},
	{"summary", "Third letter, changed.", []string{"c"}, ""},
	{"description", "Some words.", []string{"d"}, ""},
	{"aliases", "Gimel@he, G", []string{"i"}, "Gimel@he\n\n  G  "},
	{"avoid", "Gama, third", []string{"x"}, "Gama\nthird"},
	{"parents", "demo.trm.alpha#a001, Beta", []string{"p"}, "demo.trm.alpha#a001\nBeta"},
	{"references", "code=go/gamma.go, documentation=wiki/gamma.md", []string{"u"}, "code=go/gamma.go\ndocumentation=wiki/gamma.md"},
}

// Criteria 6 and 7: for each card field, the plan the card saves is the plan of `okf glossary set
// --json --dry-run` for the same edit, byte for byte (a plan with dependent findings and a refusal
// included), and the card and the CLI leave byte-equal register files.
func TestCardPlanAndRegisterEqualTheCLI(t *testing.T) {
	const term = "demo.trm.gamma#a003"
	for _, c := range cardEdits {
		viaCard, viaCLI := editRoot(t), editRoot(t)
		m := termOn(t, viaCard, "Gamma")
		r := m.planField(fieldEdit{term, "Gamma", c.field}, c.value)
		if slices.Contains(c.keys, "enter") { // a menu choice writes at once
			m = pressWrite(m, c.keys...)
		} else {
			m, _ = press(m, c.keys...)
		}
		if m.overlay == overlayText {
			m.text.area.SetValue(cmp.Or(c.text, c.value))
			m = pressWrite(m, "enter")
		}
		_, data := cliGlossary(t, viaCLI, "set", term, c.field+"="+c.value, "--dry-run")
		if got := planBytes(t, r.plans[0]); got != data {
			t.Errorf("%s: TUI plan\n%s\nCLI plan\n%s", c.field, got, data)
		}
		if m.overlay == overlayFieldConfirm {
			if planBytes(t, m.pending.plans[0]) != data {
				t.Errorf("%s: the held plan differs from the CLI plan", c.field)
			}
			m = pressWrite(m, "enter")
		}
		if m.overlay != overlayNone {
			t.Fatalf("%s: overlay %v, the card did not write", c.field, m.overlay)
		}
		if code, out := cliGlossary(t, viaCLI, "set", term, c.field+"="+c.value); code != 0 || !strings.Contains(out, `"applied": true`) {
			t.Fatalf("%s: CLI exit %d, data %s", c.field, code, out)
		}
		if a, b := register(t, viaCard), register(t, viaCLI); a != b {
			t.Errorf("%s: register files differ:\n%s\n--- CLI\n%s", c.field, a, b)
		}
	}
	root := editRoot(t)
	set, err := glossary.OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	refused := set.PlanSet(term, []string{"summary="}, glossary.NewDependentCheck(root))
	if code, data := cliGlossary(t, root, "set", term, "summary=", "--dry-run"); planBytes(t, refused) != data || code == 0 || !refused.Refused() {
		t.Errorf("refusal: TUI plan\n%s\nCLI plan (exit %d)\n%s", planBytes(t, refused), code, data)
	}
}

// Criterion 5 for Collections, which `set` does not change: the line editor plans the unassign of
// the dropped collection and the assign of the added one before it writes, each equal to `okf
// glossary unassign|assign --json`, and leaves the register the two CLI calls leave.
func TestCollectionsLineEditorEqualsUnassignAndAssign(t *testing.T) {
	const term, basics, outer = "demo.trm.alpha#a001", "demo.col.basics", "demo.col.outer"
	viaCard, viaCLI := editRoot(t), editRoot(t)
	m, _ := press(termOn(t, viaCard, "Alpha"), "o")
	if m.overlay != overlayText || m.text.area.Value() != basics {
		t.Fatalf("o: overlay %v, lines %q, want the line editor with %s", m.overlay, m.text.area.Value(), basics)
	}
	r := m.planMembership(fieldEdit{term, "Alpha", "collections"}, m.membershipChanges("a001", []string{outer}))
	if len(r.plans) != 2 {
		t.Fatalf("%d plans, want unassign and assign", len(r.plans))
	}
	for i, verb := range [][]string{{"unassign", basics}, {"assign", outer}} {
		if _, data := cliGlossary(t, viaCLI, verb[0], verb[1], term, "--dry-run"); planBytes(t, r.plans[i]) != data {
			t.Errorf("%s: TUI plan\n%s\nCLI plan\n%s", verb[0], planBytes(t, r.plans[i]), data)
		}
		if code, out := cliGlossary(t, viaCLI, verb[0], verb[1], term); code != 0 {
			t.Fatalf("%s: CLI exit %d, data %s", verb[0], code, out)
		}
	}
	m.text.area.SetValue(outer)
	if m = pressWrite(m, "enter"); m.overlay != overlayNone || m.toast == nil || m.toast.kind != toastInfo {
		t.Fatalf("overlay %v, toast %+v: want written", m.overlay, m.toast)
	}
	if a, b := register(t, viaCard), register(t, viaCLI); a != b {
		t.Errorf("register files differ:\n%s\n--- CLI\n%s", a, b)
	}
}

// soloRoot is editRoot with the own collection Solo, which a collection reference of ext points at:
// a term that joins Solo changes what ext reaches.
func soloRoot(t *testing.T) string {
	own := ownRegister + `{"id":"a009","kind":"collection","name":"Solo","form":"list","members":[]}
`
	ext := extPointing + `{"id":"e0c2","kind":"colref","name":"Solo","target":"demo.col.solo#a009"}
`
	return fixture(t, own, map[string]string{"ext": ext})
}

// Collections writes all its steps or none: a line that names no collection refuses the whole save
// (the unassign before it included); a collection named twice is assigned once; a name for a
// collection the term is already in writes nothing; esc in the box that a later step opens leaves
// the register byte for byte as it was, and enter writes every step.
func TestCollectionsLineEditorWritesAllOrNothing(t *testing.T) {
	root := soloRoot(t)
	before := register(t, root)
	save := func(name, lines string) model {
		node := termOn(t, root, "Alpha")
		node = walkTo(t, node, append([]string{"Hierarchy (all terms)"}, strings.Split(name, "/")...)...)
		m, _ := press(node, "o")
		m.text.area.SetValue(lines)
		m = pressWrite(m, "enter")
		return m
	}
	if m := save("Alpha", "Nope"); m.toast == nil || m.toast.kind != toastError || !strings.Contains(m.toast.title, "nothing written") || register(t, root) != before {
		t.Errorf("typo: toast %+v, register changed %v", m.toast, register(t, root) != before)
	}
	if m := save("Alpha", "Basics"); m.toast != nil || register(t, root) != before {
		t.Errorf("same collection by name: toast %+v, register changed %v", m.toast, register(t, root) != before)
	}
	m := save("Alpha/Beta", "Outer\ndemo.col.solo")
	if m.overlay != overlayFieldConfirm || len(m.pending.plans) != 2 || register(t, root) != before {
		t.Fatalf("overlay %v, register changed %v: want the box before any write", m.overlay, register(t, root) != before)
	}
	if esc, _ := press(m, "esc"); esc.overlay != overlayText || register(t, root) != before {
		t.Fatalf("esc at the box of step 2: register changed %v", register(t, root) != before)
	}
	m = pressWrite(m, "enter")
	if got := changedLines(t, before, register(t, root)); len(got) != 2 || !strings.Contains(got[0], `"a002"`) || !strings.Contains(got[1], `"a002"`) {
		t.Fatalf("enter: changed %q, want Outer and Solo with Beta", got)
	}
	twice := register(t, root)
	if m := save("Gamma", "Basics\ndemo.col.basics"); m.toast == nil || m.toast.kind != toastInfo {
		t.Fatalf("duplicate: toast %+v, want written once", m.toast)
	}
	if got := changedLines(t, twice, register(t, root)); len(got) != 1 || !strings.Contains(got[0], `"a003"`) {
		t.Errorf("duplicate: changed %q", got)
	}
}

// A parent that is a term reference shows as its target and saves back unchanged; after the parents
// change, which moves the node in the tree, the cursor stays on the term.
func TestParentsLineEditorKeepsTermReferenceAndCursor(t *testing.T) {
	root := editRoot(t)
	m, _ := press(walkTo(t, termOn(t, root, "Alpha"), "Hierarchy (all terms)", "Shared", "Delta"), "p")
	if got := m.text.area.Value(); got != "ext.trm.shared#e001" {
		t.Fatalf("parents of Delta: lines %q", got)
	}
	m.text.area.SetValue("ext.trm.shared#e001\nAlpha")
	if m = pressWrite(m, "enter"); m.toast == nil || m.toast.kind != toastInfo {
		t.Fatalf("toast %+v, want written", m.toast)
	}
	if !strings.Contains(register(t, root), `"parents": ["a005", "a001"]`) {
		t.Errorf("register:\n%s", register(t, root))
	}
	if n := m.gloss.focused(); n == nil || n.rec == nil || n.rec.ID != "a004" {
		t.Errorf("cursor on %v after the parents change, want Delta", n)
	}
	g, _ := press(termOn(t, root, "Gamma"), "p") // Gamma moves below Alpha: its node key changes
	g.text.area.SetValue("Alpha")
	if g = pressWrite(g, "enter"); g.gloss.focused() == nil || g.gloss.focused().label != "Gamma" {
		t.Errorf("cursor on %v after Gamma got a parent, want Gamma", g.gloss.focused())
	}
}

// Criteria 1 and 4: each key opens the line editor of its field with one value per line in the
// syntax of `set`; esc, or saving the values unchanged (blank lines and spaces aside), writes
// nothing and shows no toast; a refused value is an error toast and writes nothing.
func TestLineEditorOpensOneValuePerLine(t *testing.T) {
	root := fixture(t, cardsRegister, map[string]string{"ext": extPointing})
	before := register(t, root)
	alpha := termOn(t, root, "Alpha")
	for key, want := range map[string]string{
		"i": "Alef@he\nA", "x": "Alfa\nfirst", "u": "source=greek.alphabet\nsee=latin.a", "o": "demo.col.basics",
	} {
		m, _ := press(alpha, key)
		if m.overlay != overlayText || m.text.area.Value() != want {
			t.Fatalf("%s: overlay %v, lines %q, want %q", key, m.overlay, m.text.area.Value(), want)
		}
		m.text.area.SetValue("\n" + strings.ReplaceAll(want, "\n", "  \n\n ") + "\n")
		if next, _ := press(m, "enter"); next.overlay != overlayNone || next.toast != nil || register(t, root) != before {
			t.Errorf("%s unchanged: overlay %v, toast %+v, register changed %v", key, next.overlay, next.toast, register(t, root) != before)
		}
		m.text.area.SetValue("Changed")
		if next, _ := press(m, "esc"); next.overlay != overlayNone || next.toast != nil || register(t, root) != before {
			t.Errorf("%s esc: overlay %v, toast %+v, register changed %v", key, next.overlay, next.toast, register(t, root) != before)
		}
	}
	beta, _ := press(walkTo(t, alpha, "Hierarchy (all terms)", "Alpha", "Beta"), "p")
	if got := beta.text.area.Value(); got != "demo.trm.alpha" {
		t.Errorf("parents of Beta: lines %q", got)
	}
	assertGolden(t, "glossary-lines-parents", withTestRoot(beta))
	aliases, _ := press(alpha, "i")
	assertGolden(t, "glossary-lines-aliases", withTestRoot(aliases))
	collections, _ := press(alpha, "o")
	if v := ansi.Strip(collections.View()); !strings.Contains(v, "direct memberships, one per line") {
		t.Errorf("the Collections line editor does not say it edits direct memberships:\n%s", v)
	}
	assertGolden(t, "glossary-lines-collections", withTestRoot(collections))

	refs, _ := press(alpha, "u")
	refs.text.area.SetValue("nonsense=x")
	if m, _ := press(refs, "enter"); m.toast == nil || m.toast.kind != toastError || register(t, root) != before {
		t.Errorf("refused reference: toast %+v, register changed %v", m.toast, register(t, root) != before)
	}
	nodes := []model{termOn(t, root, "Shared"), walkTo(t, glossaryOn(t, root), "Basics"), walkTo(t, glossaryOn(t, root), "Extcol", "Brought")}
	for _, node := range nodes {
		for _, k := range []string{"i", "x", "p", "o", "u"} {
			if m, _ := press(node, k); m.overlay == overlayText {
				t.Errorf("%s opens the line editor on %q: want own terms only", k, node.gloss.focused().label)
			}
		}
	}
}

// Criteria 2 and 3: dropping a parent that another register relies on waits in the confirmation
// box; esc discards, enter writes the one `set` with parents.
func TestDroppingAParentUsedElsewhereAsksFirst(t *testing.T) {
	ext := extRegister + `{"id":"e0f2","kind":"termref","target":"demo.trm.alpha#a001","reach":"subtree"}
`
	root := fixture(t, ownRegister, map[string]string{"ext": ext})
	before := register(t, root)
	m, _ := press(walkTo(t, termOn(t, root, "Alpha"), "Hierarchy (all terms)", "Alpha", "Beta"), "p")
	m.text.area.SetValue("")
	if m, _ = press(m, "enter"); m.overlay != overlayFieldConfirm || register(t, root) != before {
		t.Fatalf("overlay %v, register changed %v: want the confirmation box", m.overlay, register(t, root) != before)
	}
	if esc, _ := press(m, "esc"); esc.overlay != overlayText || register(t, root) != before {
		t.Errorf("esc: overlay %v, register changed %v", esc.overlay, register(t, root) != before)
	}
	m = pressWrite(m, "enter")
	if got := changedLines(t, before, register(t, root)); len(got) != 1 || strings.Contains(got[0], `"parents"`) {
		t.Fatalf("enter: changed %q, want Beta without parents", got)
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

// Switching from the glossary to the search screen with showView, for example by a command of the
// command center while the query field of the view has the focus, takes the focus from that field.
func TestShowViewSearchBlursTheGlossaryField(t *testing.T) {
	m := glossaryOn(t, glossaryFixture(t, ownRegister))
	m, _ = press(m, "/")
	if !m.gloss.input.Focused() {
		t.Fatal("the query field of the view has no focus after /")
	}
	if m, _ = m.showView(screenSearch); m.gloss.input.Focused() {
		t.Error("the field of the glossary view keeps the focus on the search screen")
	}
}

// The write runs as a command: the key changes nothing on disk, the answer does (ARC-12).
func TestCardWriteRunsAsACommand(t *testing.T) {
	root := editRoot(t)
	before := register(t, root)
	m, _ := press(termOn(t, root, "Alpha"), "c")
	m.text.area.SetValue("A new summary.")
	m, cmd := press(m, "enter")
	if cmd == nil || register(t, root) != before {
		t.Fatalf("after the key: cmd %v, register changed %v; want a command and no write yet", cmd != nil, register(t, root) != before)
	}
	m = settleWrite(m, cmd)
	if register(t, root) == before || m.toast == nil || m.toast.title != "Written" {
		t.Errorf("after the answer: register changed %v, toast %+v", register(t, root) != before, m.toast)
	}
}

// A text the core refuses, and a text whose write fails, come back in the box (FRM-39): nothing is
// written, the toast says why, and the typed text is still there to fix.
func TestCardTextSurvivesARefusalAndAFailedWrite(t *testing.T) {
	root := editRoot(t)
	before := register(t, root)
	refused, _ := press(termOn(t, root, "Alpha"), "p")
	refused.text.area.SetValue("no such parent")
	refused, _ = press(refused, "enter")
	if refused.overlay != overlayText || refused.text.area.Value() != "no such parent" || register(t, root) != before ||
		refused.toast == nil || refused.toast.kind != toastError {
		t.Fatalf("refused: overlay %v, text %q, toast %+v; want the box back with the text", refused.overlay, refused.text.area.Value(), refused.toast)
	}

	m, _ := press(termOn(t, root, "Alpha"), "c")
	m.text.area.SetValue("A summary that is lost on a failed write.")
	m, cmd := press(m, "enter")
	changed := before + `{"id":"a009","kind":"term","name":"Zeta","summary":"Added meanwhile.","status":"approved"}` + "\n"
	if err := os.WriteFile(filepath.Join(root, "register.jsonl"), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	m = settleWrite(m, cmd) // the plan was made on the old register: the core stops the write
	if register(t, root) != changed || m.toast == nil || m.toast.title != "Not written" {
		t.Fatalf("failed write: register kept %v, toast %+v", register(t, root) == changed, m.toast)
	}
	if m.overlay != overlayText || m.text.area.Value() != "A summary that is lost on a failed write." {
		t.Errorf("overlay %v, text %q: want the box back with the text", m.overlay, m.text.area.Value())
	}
}

// An answer that arrives after another overlay opened leaves that overlay alone, and an answer of
// a root that is no longer the active one touches neither the tree nor the screen's boxes.
func TestRegisterAnswerNeverOverrunsTheScreen(t *testing.T) {
	root := editRoot(t)
	m := termOn(t, root, "Alpha")
	set := m.gloss.set
	reopened := false
	w := registerWrite{root: root, draft: "Summary text: lost words", retry: func(m model) (model, tea.Cmd) { reopened = true; return m, nil }}
	failed := registerWrittenMsg{registerWrite: w, err: os.ErrPermission, set: set}

	help, _ := press(m, "?")
	next, _ := help.Update(failed)
	if reopened || next.(model).overlay != overlayHelp {
		t.Errorf("answer under the help: reopened %v, overlay %v; want the help kept", reopened, next.(model).overlay)
	}
	if toast := next.(model).toast; toast == nil || !strings.Contains(toast.context, "lost words") {
		t.Errorf("toast %+v does not name the text the box could not take back", toast)
	}

	elsewhere := failed
	elsewhere.root, elsewhere.set = "/elsewhere", &glossary.Set{} // a tree of another root must not be shown
	next, _ = m.Update(elsewhere)
	got := next.(model)
	if reopened || got.overlay != overlayNone || got.gloss.set != set || got.toast == nil || !strings.HasPrefix(got.toast.context, "/elsewhere\n") {
		t.Errorf("answer of another root: reopened %v, overlay %v, tree kept %v, toast %+v", reopened, got.overlay, got.gloss.set == set, got.toast)
	}
}

// esc in the box of a held plan discards it and brings the box of the text back, so the text is not
// lost (a menu choice has no text and just closes).
func TestEscInTheFieldConfirmKeepsTheText(t *testing.T) {
	ext := extRegister + `{"id":"e0f2","kind":"termref","target":"demo.trm.alpha#a001","reach":"subtree"}
`
	root := fixture(t, ownRegister, map[string]string{"ext": ext})
	before := register(t, root)
	m, _ := press(walkTo(t, termOn(t, root, "Alpha"), "Hierarchy (all terms)", "Alpha", "Beta"), "p")
	m.text.area.SetValue("") // drops the parent that the register of ext relies on
	if m, _ = press(m, "enter"); m.overlay != overlayFieldConfirm {
		t.Fatalf("overlay %v, want the confirmation box", m.overlay)
	}
	esc, _ := press(m, "esc")
	if esc.overlay != overlayText || esc.text.caller != "card" || register(t, root) != before {
		t.Errorf("overlay %v, register changed %v: want the box of the text back", esc.overlay, register(t, root) != before)
	}
}

// One write runs at a time: a second save while the first is in flight is refused, writes nothing
// and brings its box back with the text; the answer of the first ends the lock.
func TestSecondSaveWhileAWriteRunsIsRefused(t *testing.T) {
	root := editRoot(t)
	m, _ := press(termOn(t, root, "Alpha"), "c")
	m.text.area.SetValue("First summary.")
	m, first := press(m, "enter")
	if !m.writing || first == nil {
		t.Fatalf("writing %v, cmd %v: want a running write", m.writing, first != nil)
	}
	before := register(t, root)

	m, _ = press(m, "d")
	m.text.area.SetValue("Second description.")
	m, second := press(m, "enter")
	if m.toast == nil || m.toast.title != "A write is still running" || m.toast.kind != toastWarn {
		t.Fatalf("toast %+v, want the warning", m.toast)
	}
	if m.overlay != overlayText || m.text.area.Value() != "Second description." {
		t.Errorf("overlay %v, text %q: want the box back with the text", m.overlay, m.text.area.Value())
	}
	if msg := runAll(second); msg != nil || register(t, root) != before {
		t.Errorf("the refused save ran a command (%v) or wrote", msg)
	}

	m = settleWrite(m, first)
	if m.writing || !strings.Contains(register(t, root), "First summary.") || strings.Contains(register(t, root), "Second description.") {
		t.Errorf("writing %v after the answer, register:\n%s", m.writing, register(t, root))
	}
}

// runAll runs cmd and the commands of a batch, and returns the first registerWrittenMsg, else nil.
func runAll(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			if got := runAll(c); got != nil {
				return got
			}
		}
	case registerWrittenMsg:
		return msg
	}
	return nil
}

// The confirmation of a dialog stays open while a write runs; nothing is written.
func TestDialogStaysOpenWhileAWriteRuns(t *testing.T) {
	root := dialogRoot(t)
	m := walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Gamma")
	m, _ = press(m, "D")
	m.writing = true
	m, cmd := press(m, "enter")
	if m.overlay != overlayGlossary || m.gdlg.stage != stageReview || cmd == nil && m.toast == nil {
		t.Fatalf("overlay %v, stage %v, toast %+v: want the review kept and a warning", m.overlay, m.gdlg.stage, m.toast)
	}
	if m.toast.title != "A write is still running" || runAll(cmd) != nil {
		t.Errorf("toast %+v: want the warning and no write", m.toast)
	}
}

// q and its dialog wait for a running write; ctrl+c is the way out and quits at once.
func TestQuitWaitsForTheRunningWrite(t *testing.T) {
	m := sized(t, nil)
	m.writing = true
	for _, keys := range [][]string{{"esc", "q"}, {"esc", "q", "enter"}} {
		next, cmd := press(m, keys...)
		if quits(cmd) || next.toast == nil || next.toast.title != "Writing… quit after it finishes" || next.toast.kind != toastWarn {
			t.Errorf("%v: quits %v, toast %+v; want the warning", keys, quits(cmd), next.toast)
		}
	}
	if _, cmd := press(m, "ctrl+c"); !quits(cmd) {
		t.Error("ctrl+c must quit at once, also while a write runs")
	}
}

// A term that is gone gives a toast that names the typed text instead of a box on a stale record.
func TestCardTextOfAVanishedTermIsNamedInTheToast(t *testing.T) {
	m := termOn(t, editRoot(t), "Alpha")
	next, _ := m.openCardText("zzzz", cardFields()[2], "my summary")
	if next.overlay != overlayNone || next.toast == nil || !next.toast.sticky || !strings.Contains(next.toast.context, "my summary") {
		t.Errorf("overlay %v, toast %+v: want a sticky toast with the text", next.overlay, next.toast)
	}
}
