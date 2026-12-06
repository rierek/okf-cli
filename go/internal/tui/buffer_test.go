package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// sendKey sends a key of the given type: the keys the press helper has no name for.
func sendKey(m model, types ...tea.KeyType) model {
	for _, ty := range types {
		m = feed(m, tea.KeyMsg{Type: ty})
	}
	return m
}

// research runs a new search on the list-focused model.
func research(t *testing.T, m model, query string) model {
	t.Helper()
	m, _ = press(m, "/")
	m.query.SetValue(query)
	m, cmd := press(m, "enter")
	return settle(t, m, cmd)
}

// titles are the titles of the buffer entries in order.
func titles(m model) []string {
	var out []string
	for _, e := range m.buf.Entries() {
		out = append(out, e.Title)
	}
	return out
}

// addHits buffers the hits at the given list positions, in that order.
func addHits(t *testing.T, m model, positions ...int) model {
	t.Helper()
	for _, p := range positions {
		m = m.moveCursor(p)
		m, _ = press(m, " ")
	}
	return m
}

// saveNote opens the note box on the focused hit, types text and saves.
func saveNote(m model, text string) model {
	m, _ = press(m, "n", text)
	return sendKey(m, tea.KeyEnter)
}

// Criteria 1 and 2: space adds the focused hit and marks its row, a second space removes it and
// unmarks it.
func TestSpaceTogglesHitAndMark(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	if strings.Contains(m.View(), "◆") {
		t.Fatalf("a fresh list shows a buffer mark:\n%s", m.View())
	}
	added, _ := press(m, " ")
	if len(added.buf.entries) != 1 || added.buf.entries[0].Abs != m.search.hits[0].Abs {
		t.Fatalf("buffer after space = %+v, want the focused hit", added.buf.entries)
	}
	if got := strings.Count(ansi.Strip(added.View()), "◆"); got != 1 {
		t.Errorf("view shows %d marks, want 1:\n%s", got, added.View())
	}
	if !strings.Contains(ansi.Strip(added.header(added.width-2)), "buffer 1") {
		t.Errorf("header lacks the buffer count:\n%s", added.View())
	}
	removed, _ := press(added, " ")
	if len(removed.buf.entries) != 0 || strings.Contains(ansi.Strip(removed.View()), "◆") || !strings.Contains(ansi.Strip(removed.header(removed.width-2)), "buffer 0") {
		t.Errorf("second space: buffer %+v, view:\n%s", removed.buf.entries, removed.View())
	}
	if len(m.buf.entries) != 0 || len(added.buf.entries) != 1 {
		t.Error("an earlier copy of the model changed: the buffer shares its slice")
	}
}

// space and B type inside the query field instead of acting.
func TestBufferKeysTypeInQueryField(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m, _ = press(m, "/", " ", "B", "n")
	if len(m.buf.entries) != 0 || m.screen != screenSearch || m.overlay != overlayNone {
		t.Errorf("buffer keys acted in the query field: buf %+v screen %v overlay %v", m.buf.entries, m.screen, m.overlay)
	}
	if !strings.HasSuffix(m.query.Value(), " Bn") {
		t.Errorf("query = %q, want the typed keys at its end", m.query.Value())
	}
}

// Criterion 3: the same file found by a later search, or under a symlinked spelling of the root,
// shows as buffered and is not added twice.
func TestSameFileIsOneEntryAcrossSearchesAndSpellings(t *testing.T) {
	real := fixtureRoot(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VOYAGE_API_KEY", "")
	next, _ := newModel(link, defaultSettings(), nil).Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	_, m := search(t, next.(model), "deploy")
	m = addHits(t, m, 0)
	first := m.buf.entries[0]
	if !strings.HasPrefix(first.Abs, link) {
		t.Fatalf("entry path %q is not under the symlinked root %q", first.Abs, link)
	}

	// Later search, other spelling: the root is the real path now.
	m, _ = m.setRoot(real)
	m = research(t, m, "deploy")
	if got := m.search.hits[0].Abs; got == first.Abs || !strings.HasPrefix(got, real) {
		t.Fatalf("hit path %q: want the real spelling, not %q", got, first.Abs)
	}
	if !m.buffered(0) || !strings.Contains(m.View(), "◆") {
		t.Errorf("the same file under another spelling is not shown as buffered:\n%s", m.View())
	}
	m = saveNote(m, "same file") // writes onto the entry, never a second one
	if len(m.buf.entries) != 1 || m.buf.entries[0].Note != "same file" || m.buf.entries[0].Abs != first.Abs {
		t.Errorf("buffer = %+v, want the one first entry carrying the note", m.buf.entries)
	}
	// A new search that finds the file at another rank still marks it.
	m = research(t, m, "ops incident")
	if len(m.buf.entries) != 1 {
		t.Errorf("buffer has %d entries, want 1", len(m.buf.entries))
	}
}

// Criterion 4 (searches and root changes; filters only rerun the search): the entries stay with
// their snapshot while a new search lists other hits and while the root is another one.
func TestBufferSurvivesSearchesAndRootChange(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m = addHits(t, m, 0, 1)
	want := m.buf.Entries()
	if len(want) != 2 || want[0].Title == "" || want[0].Type == "" || want[0].Bundle == "" || want[0].Abs == "" {
		t.Fatalf("entries lack their snapshot: %+v", want)
	}

	m = research(t, m, "security")
	if !slices.EqualFunc(m.buf.Entries(), want, func(a, b bufferEntry) bool { return a.id == b.id && a.Title == b.Title }) {
		t.Errorf("buffer after a new search = %+v, want %+v", m.buf.Entries(), want)
	}
	other := fixtureRoot(t)
	m, _ = m.setRoot(other)
	if !strings.Contains(ansi.Strip(m.header(m.width-2)), "buffer 2") {
		t.Errorf("header lost the count after the root change:\n%s", m.View())
	}
	m = research(t, m, "recipe")
	if got := m.buf.Entries(); len(got) != 2 || got[0].Abs != want[0].Abs || got[1].Abs != want[1].Abs {
		t.Errorf("buffer after a root change = %+v, want %+v", got, want)
	}
}

// Criterion 5: the buffer view lists the entries in the order they were added, each with title,
// type, bundle and a note marker; the accessor gives the same order.
func TestBufferViewListsInInsertionOrder(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m = addHits(t, m, 2, 0, 1)
	m = m.moveCursor(0)
	m = saveNote(m, "worth a look")
	if len(m.buf.entries) != 3 {
		t.Fatalf("buffer = %+v", m.buf.entries)
	}
	order := titles(m)
	if order[0] != m.search.hits[2].Title || order[1] != m.search.hits[0].Title || order[2] != m.search.hits[1].Title {
		t.Fatalf("accessor order = %v", order)
	}
	got := m.buf.Entries()
	got[0].Title = "changed" // the accessor hands out a copy
	if m.buf.entries[0].Title == "changed" {
		t.Error("Entries returns the buffer's own slice")
	}

	m, _ = press(m, "B")
	m.toast = nil // the ranking warning of the search covers the top right
	view := ansi.Strip(m.View())
	if m.screen != screenBuffer || !strings.Contains(view, "> "+m.root+": Buffer") {
		t.Fatalf("B did not open the buffer view:\n%s", view)
	}
	lines := strings.Split(view, "\n")
	// The list row carries the title alone (D126); the preview head card shows "<title> · <bundle>".
	row := func(i int) string {
		for _, l := range lines {
			if strings.Contains(l, order[i]) && !strings.Contains(l, order[i]+" · ") {
				return l
			}
		}
		t.Fatalf("no list row with the title of entry %d (%q):\n%s", i, order[i], view)
		return ""
	}
	at := func(i int) int { return slices.Index(lines, row(i)) }
	if !(at(0) < at(1) && at(1) < at(2)) {
		t.Errorf("rows are not in insertion order: %d %d %d", at(0), at(1), at(2))
	}
	// Only the entry that carries the note has the marker: hit 0 is the second entry.
	for i, wantMark := range []bool{false, true, false} {
		if got := strings.Contains(row(i), noteMark); got != wantMark {
			t.Errorf("entry %d: note marker = %v, want %v", i, got, wantMark)
		}
	}
	if !strings.Contains(view, "No note, press n") {
		t.Errorf("detail pane of the entry without a note lacks the hint:\n%s", view)
	}
	if noted, _ := press(m, "j"); !strings.Contains(noted.View(), "worth a look") {
		t.Errorf("detail pane of the entry with a note lacks the note:\n%s", noted.View())
	}
	back, _ := press(m, "esc")
	if back.screen != screenSearch || !strings.Contains(back.View(), "Search") {
		t.Errorf("esc did not leave the buffer view:\n%s", back.View())
	}
}

// The buffer view shows the preview of the entry under the cursor in a right pane, path among its
// metadata, and only that entry's note in the pane below, where the path does not appear.
func TestBufferViewPreviewBesideNote(t *testing.T) {
	m := feed(searchedOnFixture(t, "unused"), tea.WindowSizeMsg{Width: 320, Height: 40}) // wide: the path does not wrap
	m = addHits(t, m, 0, 1)
	m = m.moveCursor(0)
	m = saveNote(m, "worth a look")
	m, _ = press(m, "B")
	m.toast = nil
	split := func(m model) (above, below string) {
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "─ Note ") })
		if i < 0 {
			t.Fatalf("no Note pane title:\n%s", m.View())
		}
		return strings.Join(lines[:i], "\n"), strings.Join(lines[i:], "\n")
	}
	for _, title := range []string{"Buffer", "Preview"} {
		if above, _ := split(m); !strings.Contains(above, "─ "+title+" ") {
			t.Errorf("no %s pane title:\n%s", title, above)
		}
	}
	e := m.buf.entries[m.bufCursor]
	above, below := split(m)
	base := filepath.Base(e.Abs)
	if !strings.Contains(above, "─ Path ") || !strings.Contains(above, base) || !strings.Contains(above, "─ Provenance ") {
		t.Errorf("preview lacks the metadata with path %q:\n%s", base, above)
	}
	if !strings.Contains(below, "worth a look") || strings.Contains(below, base) || strings.Contains(below, "path") {
		t.Errorf("note pane must hold only the note:\n%s", below)
	}
	next, _ := press(m, "j")
	above, below = split(next)
	// Only the Path card names the file: other cards (the snippet) may link to its neighbours.
	pathRow := ""
	rows := next.bufferPreviewRows(300)
	for i, r := range rows {
		if strings.HasPrefix(ansi.Strip(r), "╭─ Path ") {
			pathRow = strings.TrimSpace(strings.Trim(ansi.Strip(rows[i+1]), "│"))
		}
	}
	if base2 := filepath.Base(next.buf.entries[1].Abs); !strings.HasSuffix(pathRow, base2) || strings.HasSuffix(pathRow, base) {
		t.Errorf("preview did not follow the cursor to %q, Path card %q:\n%s", base2, pathRow, above)
	}
	if !strings.Contains(below, "No note, press n") {
		t.Errorf("note pane of the entry without a note:\n%s", below)
	}
}

// pgdn scrolls the buffer preview, pgup and a move to another entry bring it back to the top;
// the headings of the entry's file show in the preview.
func TestBufferPreviewScrolls(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m = feed(m, tea.WindowSizeMsg{Width: 100, Height: 12})
	m = addHits(t, m, 0, 1)
	m, _ = press(m, "B")
	w, h := m.size()
	_, previewW, topH, _ := m.bufferLayout(w, h)
	rows := m.bufferPreviewRows(max(previewW-4, 1))
	if len(rows) <= topH {
		t.Fatal("preview fits the small terminal: the test proves nothing")
	}
	heads := headingsOf(m.buf.entries[0].Abs)
	if len(heads) == 0 {
		t.Fatal("the first entry has no H2 or H3 heading: the test proves nothing")
	}
	if !slices.ContainsFunc(rows, func(r string) bool { return strings.Contains(r, "- "+heads[0].Text) }) {
		t.Errorf("preview lacks the heading %q of the file: %q", heads[0].Text, rows)
	}
	m, _ = press(m, "pgdn")
	if m.bufScroll == 0 {
		t.Fatal("pgdn did not scroll the buffer preview")
	}
	m, _ = press(m, "pgup")
	if m.bufScroll != 0 {
		t.Errorf("pgup: scroll = %d, want 0", m.bufScroll)
	}
	m, _ = press(m, "pgdn", "j")
	if m.bufScroll != 0 {
		t.Errorf("a new entry keeps the scroll %d, want 0", m.bufScroll)
	}
}

// x removes the entry under the cursor; the cursor stays inside the list.
func TestBufferViewRemovesOneEntry(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m = addHits(t, m, 0, 1, 2)
	order := titles(m)
	m, _ = press(m, "B", "j", "x")
	if got := titles(m); !slices.Equal(got, []string{order[0], order[2]}) {
		t.Errorf("after x on the second entry: %v, want %v", got, []string{order[0], order[2]})
	}
	m, _ = press(m, "G", "x", "x", "x")
	if len(m.buf.entries) != 0 || m.bufCursor != 0 {
		t.Errorf("emptied buffer: entries %d, cursor %d", len(m.buf.entries), m.bufCursor)
	}
	if view := m.View(); !strings.Contains(view, "The buffer is empty.") {
		t.Errorf("empty buffer view:\n%s", view)
	}
}

// The buffer view keeps the list focus: / does not move it to the hidden query field, and tab walks
// list and preview only. A cursor left behind by entries removed on the search screen is pulled
// back into the list.
func TestBufferViewKeepsFocusAndCursor(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m = addHits(t, m, 0, 1, 2)
	m, _ = press(m, "B")
	for k, want := range map[string]focusTarget{"/": focusList, "tab": focusDetail, "shift+tab": focusDetail} {
		if next, _ := press(m, k); next.screen != screenBuffer || next.focus != want {
			t.Errorf("%s in the buffer view: screen %v, focus %v, want %v", k, next.screen, next.focus, want)
		}
	}
	m, _ = press(m, "G", "esc")
	m = m.moveCursor(0)
	m, _ = press(m, " ")
	m = m.moveCursor(1)
	m, _ = press(m, " ", "B")
	if len(m.buf.entries) != 1 || m.bufCursor != 0 {
		t.Fatalf("after removing two entries on the search screen: %d entries, cursor %d", len(m.buf.entries), m.bufCursor)
	}
	if m, _ = press(m, "n"); m.overlay != overlayText {
		t.Errorf("n on the one entry opened overlay %v", m.overlay)
	}
}

// The open text box follows a resize of the terminal.
func TestTextBoxFollowsResize(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m, _ = press(m, "n")
	m = feed(m, tea.WindowSizeMsg{Width: 50, Height: 12})
	if m.text.area.Width() != m.textWidth() || m.text.area.Height() != m.textHeight() {
		t.Errorf("text area %dx%d after resize, want %dx%d", m.text.area.Width(), m.text.area.Height(), m.textWidth(), m.textHeight())
	}
}

// Criteria 6 and 7: c asks in the red dialog; cancel keeps the buffer, confirm empties it.
func TestClearBufferConfirmAndCancel(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m = addHits(t, m, 0, 1)
	m, _ = press(m, "B", "C")
	if m.overlay != overlayConfirm || !m.confirm.destructive || !strings.Contains(m.View(), "Clear buffer?") {
		t.Fatalf("c opened overlay %v, confirm %+v:\n%s", m.overlay, m.confirm, m.View())
	}
	before := m.buf.Entries()
	for _, cancel := range []tea.KeyMsg{key("n"), key("esc")} {
		kept := feed(m, cancel)
		if kept.overlay != overlayNone || !slices.EqualFunc(kept.buf.Entries(), before, func(a, b bufferEntry) bool { return a.id == b.id }) || len(before) != 2 {
			t.Errorf("cancel with %q: overlay %v, buffer %+v", cancel.String(), kept.overlay, kept.buf.entries)
		}
	}
	for _, confirm := range []tea.KeyMsg{key("y"), key("enter")} {
		cleared := feed(m, confirm)
		if cleared.overlay != overlayNone || len(cleared.buf.entries) != 0 || !strings.Contains(ansi.Strip(cleared.header(cleared.width-2)), "buffer 0") {
			t.Errorf("confirm with %q: overlay %v, buffer %+v", confirm.String(), cleared.overlay, cleared.buf.entries)
		}
	}
	if empty := feed(feed(m, key("y")), key("C")); empty.overlay != overlayNone {
		t.Error("c on an empty buffer opened a dialog")
	}
}

// Criterion 8: saving a note puts it on the entry; n adds an unbuffered hit; esc cancels; an
// empty note clears the note and keeps the entry; a note on an unbuffered hit that is empty adds
// nothing. The text area takes several lines.
func TestNoteSaveCancelAndEmpty(t *testing.T) {
	m := searchedOnFixture(t, "unused")

	cancelled, _ := press(m, "n", "draft")
	if cancelled.overlay != overlayText || !strings.Contains(cancelled.View(), "draft") {
		t.Fatalf("n did not open the text box:\n%s", cancelled.View())
	}
	cancelled = sendKey(cancelled, tea.KeyEsc)
	if cancelled.overlay != overlayNone || len(cancelled.buf.entries) != 0 {
		t.Errorf("esc: overlay %v, buffer %+v; want a closed box and no entry", cancelled.overlay, cancelled.buf.entries)
	}
	if empty := saveNote(m, "   "); len(empty.buf.entries) != 0 {
		t.Errorf("an empty note added %+v", empty.buf.entries)
	}

	m, _ = press(m, "n", "first line")
	m = sendKey(m, tea.KeyCtrlJ)
	m, _ = press(m, "second line")
	m = sendKey(m, tea.KeyEnter)
	if m.overlay != overlayNone || len(m.buf.entries) != 1 || m.buf.entries[0].Note != "first line\nsecond line" {
		t.Fatalf("saved note: overlay %v, buffer %+v", m.overlay, m.buf.entries)
	}
	if m.buf.entries[0].Abs != m.search.hits[0].Abs {
		t.Error("the note landed on another hit")
	}

	// The box opens with the note; backspace to empty it; the entry stays.
	m, _ = press(m, "n")
	if !strings.Contains(m.View(), "first line") {
		t.Fatalf("note box does not show the saved note:\n%s", m.View())
	}
	for range "first line\nsecond line" {
		m = sendKey(m, tea.KeyBackspace)
	}
	m = sendKey(m, tea.KeyEnter)
	if len(m.buf.entries) != 1 || m.buf.entries[0].Note != "" {
		t.Errorf("empty note: buffer %+v, want the entry without a note", m.buf.entries)
	}

	// n in the buffer view writes the note of the entry under the cursor.
	m, _ = press(m, "B", "n", "from the buffer view")
	m = sendKey(m, tea.KeyEnter)
	if m.screen != screenBuffer || m.buf.entries[0].Note != "from the buffer view" {
		t.Errorf("note from the buffer view: screen %v, buffer %+v", m.screen, m.buf.entries)
	}
}

// Criterion 9: ctrl+e hands the current text to the editor and puts the edited text back into the
// input; enter then saves it. An editor error leaves the text as it was.
func TestCtrlEEditsTextInEditor(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	m := searchedOnFixture(t, fakeEditor(t, `cp "$1" `+seen+`
printf 'from the editor\nline two\n' > "$1"`))
	m, _ = press(m, "n", "typed text")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	msg := runExec(t, cmd)
	if got, _ := os.ReadFile(seen); string(got) != "typed text" {
		t.Errorf("the editor was handed %q, want the text of the input", got)
	}
	edited, ok := msg.(textEditedMsg)
	if !ok || edited.caller != noteCaller {
		t.Fatalf("editor answer = %#v, want a textEditedMsg of caller %q", msg, noteCaller)
	}
	m = feed(next.(model), msg)
	if m.overlay != overlayText || m.text.area.Value() != "from the editor\nline two" {
		t.Errorf("input = %q, overlay %v; want the edited text in the open box", m.text.area.Value(), m.overlay)
	}
	m = sendKey(m, tea.KeyEnter)
	if len(m.buf.entries) != 1 || m.buf.entries[0].Note != "from the editor\nline two" {
		t.Errorf("saved note = %+v", m.buf.entries)
	}

	// An editor that fails: toast, text unchanged.
	fail := searchedOnFixture(t, fakeEditor(t, "exit 1"))
	fail, _ = press(fail, "n", "keep me")
	_, cmd = fail.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	fail = feed(fail, runExec(t, cmd))
	if fail.text.area.Value() != "keep me" || fail.toast == nil || fail.toast.kind != toastError {
		t.Errorf("after a failing editor: input %q, toast %+v", fail.text.area.Value(), fail.toast)
	}
}

// An editor answer for a box that is closed, or of another caller, is dropped.
func TestStrayEditorAnswerIsDropped(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	closed := feed(m, textEditedMsg{caller: noteCaller, text: "late"})
	if closed.overlay != overlayNone {
		t.Errorf("an answer opened overlay %v", closed.overlay)
	}
	open, _ := press(m, "n", "mine")
	open = feed(open, textEditedMsg{caller: "task", text: "theirs"})
	if open.text.area.Value() != "mine" {
		t.Errorf("input = %q, want the answer of another caller dropped", open.text.area.Value())
	}
}

// The overlay is one reusable box: another asker passes its own title and save action.
func TestTextOverlayRunsTheCallersSave(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	var got string
	m, _ = m.openText("task", "Task prompt", "title\nbody", func(m model, text string) (model, tea.Cmd) {
		got = text
		return m, nil
	})
	if view := m.View(); !strings.Contains(view, "Task prompt") || !strings.Contains(view, "body") {
		t.Errorf("box lacks title or text:\n%s", view)
	}
	m = sendKey(m, tea.KeyEnter)
	if got != "title\nbody" || m.overlay != overlayNone {
		t.Errorf("save got %q, overlay %v", got, m.overlay)
	}
}

// An edited file refreshes the snapshot of its buffer entry and keeps note and place.
func TestEditRefreshesBufferSnapshot(t *testing.T) {
	dir := t.TempDir()
	replacement := filepath.Join(dir, "new.md")
	m := searchedOnFixture(t, fakeEditor(t, `cp `+replacement+` "$1"`))
	hit := *m.search.focused()
	original, err := os.ReadFile(hit.Abs)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(original), "description: \"How to deploy: build, ship, verify\"", "description: \"Rewritten in the editor\"", 1)
	if edited == string(original) {
		t.Fatal("precondition: the fixture text differs from the test's expectation")
	}
	if err := os.WriteFile(replacement, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	m = addHits(t, m, 1, 0)
	m = saveNote(m, "keep")
	_, cmd := press(m, "e")
	after := feed(m, runExec(t, cmd))
	if got := after.buf.entries[1]; got.Description != "Rewritten in the editor" || got.Note != "keep" || got.Abs != hit.Abs {
		t.Errorf("entry after the edit = %+v", got)
	}
	if m.buf.entries[1].Description == "Rewritten in the editor" {
		t.Error("the model before the edit changed: the buffer shares its slice")
	}
	if after.buf.entries[0].id != m.buf.entries[0].id {
		t.Error("an edit moved the entries")
	}
}

// Goldens of the two new screens on a model with a given buffer: the buffer view with a note and
// the note box.
func TestBufferGoldens(t *testing.T) {
	m := sized(t, nil)
	m.buf = buffer{entries: []bufferEntry{
		{id: "/srv/catalogue/handbook/ops/deploy.md", Abs: "/srv/catalogue/handbook/ops/deploy.md", Title: "Deploy runbook",
			Type: "runbook", Bundle: "handbook", Tags: []string{"ops", "deploy"}, Note: "Check the rollback section.\nStill current?"},
		{id: "/srv/catalogue/recipes/soup.md", Abs: "/srv/catalogue/recipes/soup.md", Title: "Leek soup", Type: "recipe", Bundle: "recipes"},
	}}
	m.focus, m.screen = focusList, screenBuffer
	assertGolden(t, "buffer_view", m)

	m, _ = press(m, "n", "Check the rollback")
	assertGolden(t, "buffer_note_box", m)

	m.overlay = overlayNone
	m, _ = press(m, "C")
	assertGolden(t, "buffer_clear_confirm", m)
}

// Criterion 4 with a real filter change: the menu choice reruns the search, the buffer is
// unchanged and the buffered hits that the new list still holds keep their mark.
func TestBufferSurvivesFilterChange(t *testing.T) {
	stateHome(t)
	_, m := search(t, onFixture(t, 200, 40), "the")
	if len(m.search.hits) < 3 {
		t.Fatalf("%d hits for the query: the test needs several", len(m.search.hits))
	}
	m = addHits(t, m, 0, 2)
	want := m.buf.Entries()
	typ := m.search.hits[0].Type

	m, cmd := choose(t, m, fieldType, typ)
	if cmd == nil {
		t.Fatal("the filter choice started no search")
	}
	before := len(m.search.hits)
	m = settle(t, m, cmd)
	if len(m.search.hits) == 0 || len(m.search.hits) >= before {
		t.Fatalf("filtered list has %d hits, want some, fewer than the %d before", len(m.search.hits), before)
	}
	if got := m.buf.Entries(); !slices.EqualFunc(got, want, func(a, b bufferEntry) bool { return a.id == b.id && a.Note == b.Note }) {
		t.Errorf("buffer after the filter change = %+v, want %+v", got, want)
	}
	marked := 0
	for i, h := range m.search.hits {
		in := slices.ContainsFunc(want, func(e bufferEntry) bool { return e.id == fileID(h.Abs) })
		if m.buffered(i) != in {
			t.Errorf("hit %s: buffered = %v, want %v", h.Path, m.buffered(i), in)
		}
		if in {
			marked++
		}
	}
	if marked == 0 {
		t.Fatal("no buffered hit survives the filter: the test proves nothing about the marks")
	}
	if got := strings.Count(ansi.Strip(m.View()), "◆"); got != marked {
		t.Errorf("view shows %d marks, want %d:\n%s", got, marked, m.View())
	}
	if !strings.Contains(ansi.Strip(m.header(m.width-2)), "buffer 2") {
		t.Errorf("header count after the filter change: %s", m.header(m.width-2))
	}
}

// Criterion 4 with a root switch through the root menu: the entries stay, the other root's hits
// are other files and unmarked, and switching back marks the file again.
func TestBufferSurvivesRootSwitchThroughRootMenu(t *testing.T) {
	stateHome(t)
	_, m := search(t, onFixture(t, 250, 40), "deploy")
	first := m.root
	m = addHits(t, m, 0)
	want := m.buf.Entries()

	other := fixtureRoot(t)
	m, cmd := switchTo(t, m, other)
	if m.root != other {
		t.Fatalf("root = %q, want %q", m.root, other)
	}
	m = settle(t, m, cmd)
	if len(m.search.hits) == 0 || !strings.HasPrefix(m.search.hits[0].Abs, other) {
		t.Fatalf("hits after the switch = %v, want hits of %s", hitPaths(m), other)
	}
	if got := m.buf.Entries(); len(got) != 1 || got[0].id != want[0].id || got[0].Abs != want[0].Abs {
		t.Errorf("buffer after the root switch = %+v, want %+v", got, want)
	}
	if strings.Contains(ansi.Strip(m.View()), "◆") || !strings.Contains(ansi.Strip(m.header(m.width-2)), "buffer 1") {
		t.Errorf("the other root's files are marked, or the count is gone:\n%s", m.View())
	}

	m, cmd = switchTo(t, m, first)
	m = settle(t, m, cmd)
	marked := 0
	for i := range m.search.hits {
		if m.buffered(i) {
			marked++
		}
	}
	if marked != 1 || len(m.buf.entries) != 1 {
		t.Errorf("back on the first root: %d marked hits, entries = %d; want the buffered file marked once", marked, len(m.buf.entries))
	}
}

// space and n with an empty result list, before and after a search without hits, do nothing.
func TestBufferKeysWithoutHitsDoNothing(t *testing.T) {
	fresh, _ := press(unreadFixture(t, 100, 30), "esc") // focus on the list, no search yet
	_, noHits := search(t, onFixture(t, 100, 30), "zzzzqqqq")
	if len(noHits.search.hits) != 0 || !noHits.search.ran {
		t.Fatalf("hits for the nonsense query: %v", hitPaths(noHits))
	}
	for name, m := range map[string]model{"no search": fresh, "no hits": noHits} {
		if m.focus != focusList {
			t.Fatalf("%s: focus = %v, want the list", name, m.focus)
		}
		got, cmd := press(m, " ", "n")
		if len(got.buf.entries) != 0 || got.overlay != overlayNone || cmd != nil {
			t.Errorf("%s: buffer %+v, overlay %v, cmd %v; want nothing to happen", name, got.buf.entries, got.overlay, cmd != nil)
		}
	}
}
