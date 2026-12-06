package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rierek/okf-cli/go/internal/glossary"
)

// guideDoc holds the marker of the collection Basics, which a rename of Basics rewrites.
const guideDoc = "# Guide\n\n<!-- okf:glossary demo.col.basics -->\nold content\n<!-- /okf:glossary -->\n"

// dialogRoot is the own project of the glossary fixture with a document that holds a block of the
// collection Basics.
func dialogRoot(t *testing.T) string {
	t.Helper()
	root := glossaryFixture(t, ownRegister)
	write(t, filepath.Join(root, "docs", "guide.md"), guideDoc)
	return root
}

// dialogOn is the glossary view on root with the real root in the model: the dialogs plan and write
// there.
func dialogOn(t *testing.T, root string) model {
	t.Helper()
	m := glossaryOn(t, root)
	m.root, m.roots = root, []string{root}
	return m
}

// goldenOf is assertGolden with the header root of the other glossary goldens, not the temporary one.
func goldenOf(t *testing.T, name string, m model) {
	t.Helper()
	m.root, m.roots = testRoot, []string{testRoot}
	assertGolden(t, name, m)
}

func readText(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// twin is a copy of the own project next to it, for the run of the core that the TUI is compared to.
func twin(t *testing.T, root string) string {
	t.Helper()
	dst := filepath.Join(filepath.Dir(root), "twin")
	if err := os.CopyFS(dst, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	return dst
}

// typeName replaces the text of the name field.
func typeName(m model, name string) model {
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	m, _ = press(next.(model), name)
	return m
}

func dialogText(m model) string { return strings.Join(m.dialogLines(), "\n") }

// Criteria 1, 2: the rename dialog shows the new handle and the files the rename rewrites before
// the author confirms; nothing is written until then; the confirmed rename writes what the core
// writes for `rename` of the same entry and name (the verb is OpenAll, PlanRename, Apply).
func TestRenameDialogShowsPlanThenWritesWhatTheCoreWrites(t *testing.T) {
	root := dialogRoot(t)
	core := twin(t, root)
	before := map[string]string{"register.jsonl": readText(t, root, "register.jsonl"), "docs/guide.md": readText(t, root, "docs/guide.md")}

	m := walkTo(t, dialogOn(t, root), "Basics")
	m, _ = press(m, "R")
	if m.overlay != overlayGlossary || m.gdlg.stage != stageName || m.gdlg.input.Value() != "Basics" {
		t.Fatalf("overlay = %v, stage = %v, name = %q: want the name field filled with the current name", m.overlay, m.gdlg.stage, m.gdlg.input.Value())
	}
	goldenOf(t, "glossary-rename-name", m)

	m, _ = press(typeName(m, "Fundamentals"), "enter")
	if m.gdlg.stage != stageReview {
		t.Fatalf("stage = %v after enter, want the review of the plan:\n%s", m.gdlg.stage, dialogText(m))
	}
	text := dialogText(m)
	for _, want := range []string{"New handle  demo.col.fundamentals#a006", "Old handle  demo.col.basics#a006", "register.jsonl", "docs/guide.md"} {
		if !strings.Contains(text, want) {
			t.Errorf("review lacks %q:\n%s", want, text)
		}
	}
	goldenOf(t, "glossary-rename-review", m)
	for rel, was := range before {
		if got := readText(t, root, rel); got != was {
			t.Fatalf("%s changed before the author confirmed:\n%s", rel, got)
		}
	}

	m = pressWrite(m, "enter")
	if m.overlay != overlayNone {
		t.Fatalf("overlay = %v after confirm, want none", m.overlay)
	}
	plan, _, err := glossary.PlanRenameAt(core, "Basics", "Fundamentals")
	if err != nil || plan.Refused() {
		t.Fatalf("core plan: %v, refused: %v", err, plan.Refused())
	}
	if err := plan.Apply(core); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"register.jsonl", "docs/guide.md"} {
		if got, want := readText(t, root, rel), readText(t, core, rel); got != want {
			t.Errorf("%s differs from the core's rename:\n%s\nwant\n%s", rel, got, want)
		}
		if readText(t, root, rel) == before[rel] {
			t.Errorf("%s was not rewritten", rel)
		}
	}
	if got := labels(m); got[1] != " Fundamentals" {
		t.Errorf("tree rows = %q, want the renamed collection", got)
	}
	if n := m.gloss.focused(); n == nil || n.label != "Fundamentals" {
		t.Errorf("the cursor left the renamed node: %v", n)
	}
}

// Criterion 2 (no write on cancel): esc in the review returns to the name field, esc there closes.
func TestRenameDialogEscWritesNothing(t *testing.T) {
	root := dialogRoot(t)
	was := readText(t, root, "register.jsonl")
	m, _ := press(walkTo(t, dialogOn(t, root), "Basics"), "R")
	m, _ = press(typeName(m, "Fundamentals"), "enter", "esc")
	if m.overlay != overlayGlossary || m.gdlg.stage != stageName || m.gdlg.input.Value() != "Fundamentals" {
		t.Fatalf("esc in the review: overlay = %v, stage = %v, name = %q: want the name field with the typed name", m.overlay, m.gdlg.stage, m.gdlg.input.Value())
	}
	m, _ = press(m, "esc")
	if m.overlay != overlayNone {
		t.Fatalf("overlay = %v, want none", m.overlay)
	}
	if got := readText(t, root, "register.jsonl"); got != was {
		t.Errorf("register changed:\n%s", got)
	}
}

// What the core refuses, the dialog shows, and nothing is written: a name that another term holds.
func TestRenameDialogShowsTheRefusal(t *testing.T) {
	root := dialogRoot(t)
	was := readText(t, root, "register.jsonl")
	m := walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Alpha")
	m, _ = press(m, "R")
	m, _ = press(typeName(m, "Beta"), "enter")
	if m.gdlg.stage != stageRefused {
		t.Fatalf("stage = %v, want the refusal:\n%s", m.gdlg.stage, dialogText(m))
	}
	if text := dialogText(m); !strings.Contains(text, "Beta") || !strings.Contains(text, "Nothing is written.") {
		t.Errorf("refusal text:\n%s", text)
	}
	goldenOf(t, "glossary-rename-refused", m)
	m, _ = press(m, "enter", "enter") // the refusal goes back to the name, enter shows the same refusal again
	if m.gdlg.stage != stageRefused { // enter on the name field plans again: the same refusal
		t.Fatalf("stage = %v, want the refusal again", m.gdlg.stage)
	}
	if got := readText(t, root, "register.jsonl"); got != was {
		t.Errorf("register changed:\n%s", got)
	}
}

// R and D act on entries of the own register: on a foreign term, a term reference and the root they
// open no dialog, and the head card does not offer R (D stays out of the footer and the head card, in
// the help only). R takes no collection reference; D does.
func TestWriteKeysActOnOwnEntriesOnly(t *testing.T) {
	root := dialogRoot(t)
	for _, c := range []struct {
		path           []string
		rename, remove bool
	}{
		{nil, false, false},
		{[]string{"Basics", "Shared"}, false, false}, // the term of project ext, brought by the reference
		{[]string{"Basics", "Alpha"}, true, true},
		{[]string{"Basics"}, true, true},
		{[]string{"Extcol"}, false, true},
	} {
		m := dialogOn(t, root)
		if c.path != nil {
			m = walkTo(t, m, c.path...)
		}
		for _, k := range []struct {
			key  string
			want bool
		}{{"R", c.rename}, {"D", c.remove}} {
			if got := headHints(m); k.key == "R" && strings.Contains(got, "(R)") != k.want {
				t.Errorf("cursor on %v: head card %q offers R, want %v", c.path, got, k.want)
			}
			next, _ := press(m, k.key)
			if got := next.overlay == overlayGlossary; got != k.want {
				t.Errorf("cursor on %v: %s opens a dialog = %v, want %v", c.path, k.key, got, k.want)
			}
		}
	}
}

// A write that the core stops (the register changed since the plan) leaves the file alone, says so,
// and the tree shows what is on disk now.
func TestDialogDriftReloadsTheTree(t *testing.T) {
	root := dialogRoot(t)
	m := walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Gamma")
	m, _ = press(m, "D")
	if m.gdlg.stage != stageReview {
		t.Fatalf("stage = %v, want the confirmation", m.gdlg.stage)
	}
	path := filepath.Join(root, "register.jsonl")
	added := readText(t, root, "register.jsonl") + `{"id":"a009","kind":"term","name":"Zeta","summary":"Added meanwhile.","status":"approved"}` + "\n"
	write(t, path, added)
	m = pressWrite(m, "enter")
	if m.toast == nil || m.toast.kind != toastError || !strings.Contains(m.toast.title, "Not written") {
		t.Fatalf("toast = %+v, want the error that nothing was written", m.toast)
	}
	if got := readText(t, root, "register.jsonl"); got != added {
		t.Errorf("register changed by the refused write:\n%s", got)
	}
	if len(m.gloss.set.Own.ByID("a009")) == 0 || !strings.Contains(strings.Join(labels(m), "\n"), "Zeta") {
		t.Error("the tree was not read again after the drift")
	}
}

// Criterion 3: a term with no use is removed only after the confirmation; the write is the core's
// tombstone.
func TestRemoveUnusedTermAsksFirst(t *testing.T) {
	root := dialogRoot(t)
	core := twin(t, root)
	was := readText(t, root, "register.jsonl")

	m := walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Gamma")
	m, _ = press(m, "D")
	if m.overlay != overlayGlossary || m.gdlg.stage != stageReview {
		t.Fatalf("overlay = %v, stage = %v: want the confirmation", m.overlay, m.gdlg.stage)
	}
	if got := readText(t, root, "register.jsonl"); got != was {
		t.Fatalf("register changed before the confirmation:\n%s", got)
	}
	goldenOf(t, "glossary-remove-confirm", m)

	m, _ = press(m, "esc")
	if m.overlay != overlayNone || readText(t, root, "register.jsonl") != was {
		t.Fatalf("esc: overlay = %v or the register changed", m.overlay)
	}

	m = pressWrite(m, "D", "enter")
	plan, err := glossary.PlanRemoveAt(core, "Gamma")
	if err != nil || plan.Refused() {
		t.Fatalf("core plan: %v, refused: %v", err, plan.Refused())
	}
	if err := plan.Apply(core); err != nil {
		t.Fatal(err)
	}
	got := readText(t, root, "register.jsonl")
	if got != readText(t, core, "register.jsonl") {
		t.Errorf("register differs from the core's remove:\n%s", got)
	}
	if !strings.Contains(got, `{"id": "a003", "kind": "removed"}`) {
		t.Errorf("no tombstone of a003:\n%s", got)
	}
	for _, l := range labels(m) {
		if strings.Contains(l, "Gamma") {
			t.Errorf("the tree still lists Gamma: %q", labels(m))
		}
	}
}

// Criterion 4: a use of the term refuses the remove; the dialog lists every place the core names,
// and the term stays in the register.
func TestRemoveUsedTermShowsEveryPlace(t *testing.T) {
	root := dialogRoot(t)
	was := readText(t, root, "register.jsonl")
	m := walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Alpha")
	m, _ = press(m, "D")
	if m.gdlg.stage != stageRefused {
		t.Fatalf("stage = %v, want the refusal:\n%s", m.gdlg.stage, dialogText(m))
	}
	plan, err := glossary.PlanRemoveAt(root, "Alpha")
	if err != nil || len(plan.Refusals) < 2 {
		t.Fatalf("core plan: %v, %d refusals; want the parent and the member use at least", err, len(plan.Refusals))
	}
	text := dialogText(m)
	for _, r := range plan.Refusals {
		if !strings.Contains(strings.Join(strings.Fields(text), " "), strings.Join(strings.Fields(r.Message), " ")) {
			t.Errorf("the dialog lacks the place %q:\n%s", r.Message, text)
		}
	}
	goldenOf(t, "glossary-remove-refused", m)
	m, _ = press(m, "enter", "enter") // enter closes a refusal and acts on nothing
	if m.overlay != overlayNone {
		t.Errorf("overlay = %v, want none", m.overlay)
	}
	if got := readText(t, root, "register.jsonl"); got != was {
		t.Errorf("register changed:\n%s", got)
	}
}

// Every place stays reachable when the list is longer than the box: the dialog scrolls.
func TestRemoveRefusalScrollsToTheLastPlace(t *testing.T) {
	var own strings.Builder
	own.WriteString(`{"id":"a001","kind":"term","name":"Root","summary":"R.","status":"approved"}` + "\n")
	for i := 2; i <= 30; i++ {
		fmt.Fprintf(&own, `{"id":"a%03x","kind":"term","name":"Child%02d","summary":"C.","status":"approved","parents":["a001"]}`+"\n", i, i)
	}
	root := glossaryFixture(t, own.String())
	m := walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Root")
	m, _ = press(m, "D")
	if m.gdlg.stage != stageRefused || len(m.dialogLines()) <= m.bodyRows(len(m.dialogLines())) {
		t.Fatalf("stage = %v, %d lines, %d rows: want a refusal longer than the box", m.gdlg.stage, len(m.dialogLines()), m.bodyRows(len(m.dialogLines())))
	}
	if strings.Contains(m.View(), "child30") {
		t.Fatal("the last place shows before any scrolling")
	}
	if paged, _ := press(m, "pgdn"); paged.gdlg.scroll != m.bodyRows(len(m.dialogLines())) {
		t.Errorf("pgdn scrolled to %d, want a page of %d rows", paged.gdlg.scroll, m.bodyRows(len(m.dialogLines())))
	}
	for range len(m.dialogLines()) {
		m, _ = press(m, "j")
	}
	if !strings.Contains(m.View(), "child30") {
		t.Errorf("the last place is out of reach after scrolling:\n%s", m.View())
	}
}

// Criteria 5, 7: space on a collection puts the pair, and only the pair, into the buffer: no overlay
// opens and no document is asked for. The export has no path line.
func TestMarkerEntryPutsThePairIntoTheBuffer(t *testing.T) {
	root := dialogRoot(t)
	m := walkTo(t, dialogOn(t, root), "Basics")
	m, _ = press(m, " ")
	if m.overlay != overlayNone {
		t.Fatalf("overlay = %v: the marker entry offers no picker", m.overlay)
	}
	if len(m.buf.entries) != 1 {
		t.Fatalf("buffer holds %d entries, want the marker", len(m.buf.entries))
	}
	pair := "<!-- okf:glossary demo.col.basics -->\n<!-- /okf:glossary -->\n"
	e := m.buf.entries[0]
	if e.Export != pair || e.Abs != "" {
		t.Errorf("entry export = %q, abs = %q", e.Export, e.Abs)
	}
	out := exportText(m.buf.Entries())
	if !strings.Contains(out, "\n"+pair) || strings.Contains(out, "@") {
		t.Errorf("export lacks the pair or names a path:\n%s", out)
	}
	m, _ = press(m, " ")
	if len(m.buf.entries) != 0 {
		t.Errorf("a second key press left %d entries, want the marker taken out", len(m.buf.entries))
	}
	m, _ = press(m, " ", "esc", "B")
	if m.screen != screenBuffer {
		t.Fatalf("screen = %v, want the buffer", m.screen)
	}
	goldenOf(t, "glossary-marker-buffer", m)
}

// Space acts on a collection, a collection reference and a term: the root and the hierarchy node
// ignore it.
func TestBufferToggleActsOnEntriesOnly(t *testing.T) {
	root := dialogRoot(t)
	for _, c := range []struct {
		path []string
		want int
	}{{nil, 0}, {[]string{"Hierarchy (all terms)"}, 0}, {[]string{"Hierarchy (all terms)", "Alpha"}, 1}, {[]string{"Extcol"}, 1}} {
		m := dialogOn(t, root)
		if c.path != nil {
			m = walkTo(t, m, c.path...)
		}
		m, _ = press(m, " ")
		if len(m.buf.entries) != c.want || m.overlay != overlayNone {
			t.Errorf("cursor on %v: %d entries, overlay %v; want %d entries and no overlay", c.path, len(m.buf.entries), m.overlay, c.want)
		}
	}
}

// Space on a term puts it into the buffer as a glossary term with its pointer; a second press takes
// it out again. The export names the term, its type, the summary and the pointer.
func TestSpaceOnATermTogglesItInTheBuffer(t *testing.T) {
	root := dialogRoot(t)
	m := walkTo(t, dialogOn(t, root), "Hierarchy (all terms)", "Alpha")
	rec := m.gloss.focused().rec
	m, _ = press(m, " ")
	if len(m.buf.entries) != 1 {
		t.Fatalf("buffer holds %d entries, want the term", len(m.buf.entries))
	}
	ptr := "demo.trm.alpha#" + rec.ID
	e := m.buf.entries[0]
	if e.Type != "glossary term" || e.Title != "Alpha" || e.Export != "`"+ptr+"`\n" || e.Abs != "" {
		t.Errorf("entry = %+v, want a glossary term Alpha with pointer %s", e, ptr)
	}
	out := exportText(m.buf.Entries())
	for _, want := range []string{"## Alpha\n", "type: glossary term", rec.Summary, "`" + ptr + "`"} {
		if !strings.Contains(out, want) {
			t.Errorf("export lacks %q:\n%s", want, out)
		}
	}
	if m, _ = press(m, " "); len(m.buf.entries) != 0 {
		t.Errorf("a second press left %d entries, want the term taken out", len(m.buf.entries))
	}
}

// Criterion 6: the pair the buffer holds, placed in a document, is filled by `update` with what
// `render` prints for the collection.
func TestMarkerPairIsFilledByUpdate(t *testing.T) {
	root := dialogRoot(t)
	m := walkTo(t, dialogOn(t, root), "Basics")
	m, _ = press(m, " ")
	pair := m.buf.entries[0].Export
	write(t, filepath.Join(root, "docs", "placed.md"), "# Placed\n\n"+pair+"\nafter\n")

	set, err := glossary.OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	edits, err := set.PlanUpdate(root, []string{"docs/placed.md"})
	if err != nil {
		t.Fatal(err)
	}
	if err := glossary.ApplyDocs(root, edits); err != nil {
		t.Fatal(err)
	}
	col, err := set.Own.Collection("demo.col.basics")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Placed\n\n<!-- okf:glossary demo.col.basics -->\n" + set.Render(col).Text + "<!-- /okf:glossary -->\n\nafter\n"
	if got := readText(t, root, "docs/placed.md"); got != want || set.Render(col).Text == "" {
		t.Errorf("document after update:\n%s\nwant\n%s", got, want)
	}
}

// A name longer than the box scrolls inside the name field of the rename dialog: its end and the
// cursor stay visible.
func TestRenameDialogShowsTheEndOfALongName(t *testing.T) {
	m := walkTo(t, dialogOn(t, dialogRoot(t)), "Basics")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = press(next.(model), "R")
	m = typeName(m, strings.Repeat("a", 160)+"END")
	box := m.glossaryDialogBox()
	if !strings.Contains(box, "END") {
		t.Errorf("the end of the name is not visible:\n%s", box)
	}
	if lipgloss.Width(box) != m.modalWidth(modalLarge)+2 {
		t.Errorf("box is %d wide, want %d", lipgloss.Width(box), m.modalWidth(modalLarge)+2)
	}
}

// A rename that the core stops at the write comes back as the name field with the typed name.
func TestFailedRenameWriteKeepsTheTypedName(t *testing.T) {
	root := dialogRoot(t)
	m := walkTo(t, dialogOn(t, root), "Basics")
	m, _ = press(m, "R")
	m, _ = press(typeName(m, "Fundamentals"), "enter")
	if m.gdlg.stage != stageReview {
		t.Fatalf("stage = %v, want the review", m.gdlg.stage)
	}
	m, cmd := press(m, "enter")
	added := readText(t, root, "register.jsonl") + `{"id":"a009","kind":"term","name":"Zeta","summary":"Added meanwhile.","status":"approved"}` + "\n"
	write(t, filepath.Join(root, "register.jsonl"), added)
	m = settleWrite(m, cmd)
	if m.toast == nil || m.toast.title != "Not written" || readText(t, root, "register.jsonl") != added {
		t.Fatalf("toast = %+v, register kept %v", m.toast, readText(t, root, "register.jsonl") == added)
	}
	if m.overlay != overlayGlossary || m.gdlg.stage != stageName || m.gdlg.input.Value() != "Fundamentals" || !m.gdlg.input.Focused() {
		t.Errorf("overlay %v, stage %v, name %q: want the focused name field with the typed name", m.overlay, m.gdlg.stage, m.gdlg.input.Value())
	}
}

// headHints is the bottom border of the head card of the node under the cursor, where R and O show.
func headHints(m model) string {
	for _, l := range m.glossaryCards(80, 40) {
		if l = ansi.Strip(l); strings.HasPrefix(l, "╰") {
			return l
		}
	}
	return ""
}

// The footer depends on the view and the focus, not on the row under the cursor: the cursor on a
// collection, a term, a term reference and the root gives the same hints in the list and the filter
// bar. In the Preview pane the one hint that follows the focused card field (enter edits) may come
// and go with the node, but the footer keeps its height. R and O live in the head card instead.
// The focus moves with tab, so the card field is set as in use.
func TestGlossaryFooterIgnoresTheRow(t *testing.T) {
	root := dialogRoot(t)
	text := func(m model) string { return ansi.Strip(renderBindings(m.glossaryFooter())) }
	rows := [][]string{nil, {"Basics"}, {"Basics", "Alpha"}, {"Basics", "Shared"}, {"Extcol"}}
	for _, focus := range []focusTarget{focusList, focusFilter, focusDetail} {
		var want string
		var wantH int
		fields := 0
		for i, path := range rows {
			m := dialogOn(t, root)
			if path != nil {
				m = walkTo(t, m, path...)
			}
			for range 20 { // tab walks the focus ring the way a user does, and sets the card field
				if m.focus == focus {
					break
				}
				m, _ = press(m, "tab")
			}
			if m.focus != focus {
				t.Fatalf("cursor on %v: tab never reached focus %v", path, focus)
			}
			if focus == focusDetail && m.gloss.field != "" {
				fields++
			}
			got, h := text(m), lipgloss.Height(footer(renderBindings(m.glossaryFooter()), 98))
			if i == 0 {
				want, wantH = got, h
			}
			if h != wantH || (focus != focusDetail && got != want) {
				t.Errorf("focus %v, cursor on %v: footer %q (%d lines), want %q (%d lines)", focus, path, got, h, want, wantH)
			}
		}
		if focus == focusDetail && (fields == 0 || fields == len(rows)) {
			t.Errorf("detail focus: %d of %d rows have a card field, the test must cover rows with and without one", fields, len(rows))
		}
	}
}
