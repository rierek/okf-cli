package tui

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/find"
	"nas/volume1/data/git/okf-tools/go/internal/navigation"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// searchQueries are queries with several hits on the fixture catalogue, in lexical mode.
var searchQueries = []string{"deploy", "security", "the", "ops incident", "recipe"}

// onFixture is a start model on a copy of the fixture catalogue, sized w×h, with the snapshot read
// as Init's command does. The Voyage key is off, so no search reaches the network.
func onFixture(t *testing.T, w, h int) model {
	return withSnapshot(t, unreadFixture(t, w, h))
}

// unreadFixture is onFixture before the snapshot has arrived.
func unreadFixture(t *testing.T, w, h int) model {
	t.Helper()
	t.Setenv("VOYAGE_API_KEY", "")
	next, _ := newModel(fixtureRoot(t), defaultSettings(), nil).Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(model)
}

// settle runs the commands cmd stands for, feeds the answers back and returns the model. Commands
// the answers return (timers) and spinner ticks are dropped.
func settle(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = settle(t, m, c)
		}
		return m
	}
	if _, tick := msg.(spinner.TickMsg); tick || msg == nil {
		return m
	}
	next, _ := m.Update(msg) // the follow-up is a timer: not run
	return next.(model)
}

// search types query into the field and presses enter; done is the model after the answer.
func search(t *testing.T, m model, query string) (running model, done model) {
	t.Helper()
	running, cmd := press(m, query, "enter")
	return running, settle(t, running, cmd)
}

var (
	appOnce sync.Once
	app     *cli.App
)

// testApp is the command line of okf with the commands the tests compare against. Commands
// register once per process.
func testApp() *cli.App {
	appOnce.Do(func() {
		app = cli.NewApp()
		find.Register(app)
		navigation.Register(app)
	})
	return app
}

// cliPaths are the paths `okf find <query> --limit 50 [extra...]` lists, in order, from the
// command's own handler.
func cliPaths(t *testing.T, root, query string, extra ...string) []string {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"find", query, "--limit", "50", "--json"}, extra...))
	if err != nil {
		t.Fatal(err)
	}
	data, err := parsed.Handler(root, parsed.Args)
	if err != nil {
		t.Fatal(err)
	}
	hits, _ := data.(pyjson.Obj).Get("hits")
	var paths []string
	for _, h := range hits.([]pyjson.Obj) {
		p, _ := h.Get("path")
		paths = append(paths, p.(string))
	}
	return paths
}

func hitPaths(m model) []string {
	var paths []string
	for _, h := range m.search.hits {
		paths = append(paths, h.Path)
	}
	return paths
}

// US 3, criterion 1: enter lists the hits of `okf find <query> --limit 50` in the same order.
func TestEnterListsTheHitsOfOkfFind(t *testing.T) {
	m := onFixture(t, 200, 40)
	for _, q := range searchQueries {
		_, done := search(t, m, q)
		want := cliPaths(t, m.root, q)
		if got := hitPaths(done); !slices.Equal(got, want) {
			t.Errorf("query %q: list = %v, want the CLI order %v", q, got, want)
		}
		// The list column of the screen shows the titles in the same order.
		lw, _, _ := done.geometry()
		var column []string
		for _, line := range strings.Split(ansi.Strip(done.View()), "\n") {
			column = append(column, line[:min(len(line), lw)])
		}
		last := 0
		for i, h := range done.search.hits {
			at := slices.IndexFunc(column[last:], func(l string) bool { return strings.Contains(l, h.Title) })
			if at < 0 {
				t.Errorf("query %q: list column lacks hit %d %q after row %d", q, i, h.Title, last)
				break
			}
			last += at + 1
		}
	}
	if len(cliPaths(t, m.root, "deploy")) < 2 {
		t.Fatal("fixture gives fewer than two hits for deploy: the order proves nothing")
	}
}

// Criterion 4: while a search runs the keys still act and an indicator shows.
func TestRunningSearchKeepsReactingToKeys(t *testing.T) {
	m, cmd := press(onFixture(t, 100, 30), "deploy", "enter")
	if !m.search.running || !strings.Contains(m.View(), "searching") {
		t.Fatalf("running = %v; want a running search with an indicator:\n%s", m.search.running, m.View())
	}
	m, _ = press(m, "?")
	if m.overlay != overlayHelp {
		t.Errorf("? during the search: overlay = %v, want the help", m.overlay)
	}
	m, _ = press(m, "esc")
	m, _ = press(m, "/", "x")
	if m.focus != focusQuery || !strings.HasSuffix(m.query.Value(), "x") {
		t.Errorf("/ and typing during the search: focus = %v, query = %q", m.focus, m.query.Value())
	}
	m = settle(t, m, cmd)
	if m.search.running || strings.Contains(m.View(), "searching") {
		t.Errorf("indicator stays after the answer:\n%s", m.View())
	}
	if len(m.search.hits) == 0 {
		t.Error("the answer of the search did not arrive")
	}
}

// Criterion 2 and 8: the detail pane shows every field of the focused hit and its H2/H3 contents.
func TestDetailPaneShowsTheFocusedHit(t *testing.T) {
	m := onFixture(t, 400, 40)
	_, m = search(t, m, "deploy")
	h := m.search.focused()
	if h == nil {
		t.Fatal("no hit")
	}
	rows := ansi.Strip(strings.Join(m.detailRows(400), "\n"))
	for _, want := range []string{
		h.Title, h.Type, h.Bundle, "─ Tags ", strings.Join(h.Tags, ", "), "─ Provenance ", h.Provenance,
		"─ Tier ", h.Tier, "─ Stale ", "─ Path ", h.Abs, "─ Description ", h.Description, "─ Snippet ", h.Snippet, "─ Contents ",
	} {
		if !strings.Contains(rows, want) {
			t.Errorf("detail pane lacks %q:\n%s", want, rows)
		}
	}
	if h.Type == "" || h.Description == "" || h.Snippet == "" || len(h.Tags) == 0 {
		t.Errorf("hit %+v: fixture hit should have type, description, snippet and tags", h)
	}
	if !strings.HasPrefix(h.Abs, m.root+"/") || !strings.HasSuffix(h.Abs, h.Path+".md") {
		t.Errorf("Abs = %q, want <root>/<path>.md", h.Abs)
	}
	if !strings.Contains(m.View(), h.Abs) {
		t.Errorf("the absolute path is not on screen:\n%s", m.View())
	}
}

// tocLevels2and3 is `okf toc <path> --level 0` filtered to H2 and H3, as "level text".
func tocLevels2and3(t *testing.T, root, path string) []string {
	t.Helper()
	parsed, err := testApp().Parse([]string{"toc", path, "--level", "0", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := parsed.Handler(root, parsed.Args)
	if err != nil {
		t.Fatal(err)
	}
	heads, _ := data.(pyjson.Obj).Get("headings")
	var out []string
	for _, h := range heads.([]pyjson.Obj) {
		level, _ := h.Get("level")
		text, _ := h.Get("text")
		if level == 2 || level == 3 {
			out = append(out, text.(string))
		}
	}
	return out
}

// Criterion 8: the contents of every hit are the H2/H3 headings `okf toc --level 0` returns, in
// document order.
func TestDetailContentsMatchOkfToc(t *testing.T) {
	m := onFixture(t, 200, 40)
	withHeadings := 0
	for _, q := range searchQueries {
		_, done := search(t, m, q)
		for i := range done.search.hits {
			done = done.moveCursor(i)
			var got []string
			for _, h := range done.search.headings {
				got = append(got, h.Text)
			}
			path := done.search.hits[i].Path
			want := tocLevels2and3(t, m.root, path)
			if !slices.Equal(got, want) {
				t.Errorf("%s: contents = %v, want %v", path, got, want)
			}
			if len(want) > 0 {
				withHeadings++
				rows := strings.Join(done.detailRows(200), "\n")
				at := -1
				for _, text := range want {
					next := strings.Index(rows[max(at, 0):], "- "+text)
					if next < 0 {
						t.Errorf("%s: detail lacks heading %q in order:\n%s", path, text, rows)
						break
					}
					at = max(at, 0) + next + 1
				}
			}
		}
	}
	if withHeadings == 0 {
		t.Fatal("no fixture hit has H2/H3 headings: the test proves nothing")
	}
}

// Criterion 3: j/k and the arrow keys move the focus by one hit and the detail pane follows.
func TestCursorMovesAndDetailFollows(t *testing.T) {
	_, m := search(t, onFixture(t, 200, 40), "the")
	if len(m.search.hits) < 3 {
		t.Fatalf("fixture gives %d hits for the, want at least 3", len(m.search.hits))
	}
	if m.focus != focusList {
		t.Fatalf("focus after the search = %v, want the list", m.focus)
	}
	steps := []struct {
		key  string
		want int
	}{{"j", 1}, {"down", 2}, {"k", 1}, {"up", 0}, {"k", 0}, {"G", len(m.search.hits) - 1}, {"j", len(m.search.hits) - 1}, {"g", 0}}
	for _, s := range steps {
		if s.key == "down" {
			m, _ = pressKey(m, tea.KeyDown)
		} else if s.key == "up" {
			m, _ = pressKey(m, tea.KeyUp)
		} else {
			m, _ = press(m, s.key)
		}
		if m.search.cursor != s.want {
			t.Fatalf("after %s: cursor = %d, want %d", s.key, m.search.cursor, s.want)
		}
		h := m.search.hits[s.want]
		if rows := strings.Join(m.detailRows(200), "\n"); !strings.Contains(rows, h.Abs) {
			t.Errorf("after %s: detail pane shows another hit, want path %s:\n%s", s.key, h.Abs, rows)
		}
	}
}

func pressKey(m model, t tea.KeyType) (model, tea.Cmd) {
	next, cmd := m.Update(tea.KeyMsg{Type: t})
	return next.(model), cmd
}

// Criterion 5: a warning of the ranking shows as a toast. The fixture has no lexical index, which
// the ranking announces.
func TestWarningShowsAsToast(t *testing.T) {
	_, m := search(t, onFixture(t, 100, 30), "deploy")
	if m.toast == nil || m.toast.kind != toastWarn || !strings.Contains(m.toast.title, "lexical index absent") {
		t.Fatalf("toast = %+v, want the warning of the missing lexical index", m.toast)
	}
	if !strings.Contains(m.View(), "lexical index absent") {
		t.Errorf("the toast is not on screen:\n%s", m.View())
	}
}

// Criterion 6: no hit says so in the list area.
func TestNoHitsSaysSo(t *testing.T) {
	_, m := search(t, onFixture(t, 100, 30), "zzzqqqxxx")
	if len(m.search.hits) != 0 {
		t.Fatalf("hits = %d, want none", len(m.search.hits))
	}
	if out := m.View(); !strings.Contains(out, `No hits for "zzzqqqxxx".`) {
		t.Errorf("view does not say there is no hit:\n%s", out)
	}
}

// A query without a searchable term finds nothing and says so like any other empty search.
func TestQueryWithoutTermsSaysNoHits(t *testing.T) {
	_, m := search(t, onFixture(t, 100, 30), "!!")
	if !m.search.ran || len(m.search.hits) != 0 || m.search.running {
		t.Fatalf("search state = %+v, want a finished search without hits", m.search)
	}
	if out := m.View(); !strings.Contains(out, `No hits for "!!".`) {
		t.Errorf("view does not say there is no hit:\n%s", out)
	}
}

// A failed search shows an error toast, ends the running indicator and keeps the old list.
func TestFailedSearchShowsErrorToast(t *testing.T) {
	_, m := search(t, onFixture(t, 100, 30), "deploy")
	before := hitPaths(m)
	m, _ = press(m, "/", " ", "x", "enter")
	if !m.search.running {
		t.Fatal("second search did not start")
	}
	next, _ := m.Update(searchDoneMsg{seq: m.search.seq, query: "deploy x", err: errors.New("boom")})
	m = next.(model)
	if m.search.running || strings.Contains(m.View(), "searching") {
		t.Error("the running indicator stays after the failure")
	}
	if m.toast == nil || m.toast.kind != toastError || m.toast.title != "Search failed" || m.toast.context != "boom" {
		t.Fatalf("toast = %+v, want the error toast naming the failure", m.toast)
	}
	if got := hitPaths(m); !slices.Equal(got, before) {
		t.Errorf("list after the failure = %v, want the old list %v", got, before)
	}
}

// Criterion 7: a second search replaces the list and the query stays editable.
func TestSecondSearchReplacesTheList(t *testing.T) {
	_, m := search(t, onFixture(t, 200, 40), "deploy")
	first := hitPaths(m)
	m, _ = press(m, "/")
	if m.focus != focusQuery || !m.query.Focused() || m.query.Value() != "deploy" {
		t.Fatalf("after /: focus = %v, query = %q; want the query field, still holding the query", m.focus, m.query.Value())
	}
	m, cmd := press(m, " ", "security", "enter")
	m = settle(t, m, cmd)
	if m.query.Value() != "deploy security" {
		t.Errorf("query = %q, want the edited text", m.query.Value())
	}
	want := cliPaths(t, m.root, "deploy security")
	if got := hitPaths(m); !slices.Equal(got, want) || slices.Equal(got, first) {
		t.Errorf("second list = %v, want %v, different from the first %v", got, want, first)
	}
	if m.search.cursor != 0 {
		t.Errorf("cursor = %d after a new search, want 0", m.search.cursor)
	}
}

// An answer of an older search never replaces the answer of a newer one.
func TestOlderAnswerIsDropped(t *testing.T) {
	m := onFixture(t, 100, 30)
	m, first := press(m, "deploy", "enter")
	m, _ = press(m, "/")
	m.query.SetValue("security")
	m, second := press(m, "enter")
	m = settle(t, m, second)
	want := hitPaths(m)
	m = settle(t, m, first)
	if got := hitPaths(m); !slices.Equal(got, want) || m.search.query != "security" {
		t.Errorf("after the late answer: query %q hits %v, want %v", m.search.query, got, want)
	}
}

// A blank query lists the snapshot at once, in title order, and starts no search.
func TestBlankQueryListsTheSnapshot(t *testing.T) {
	m := withSnapshot(t, onFixture(t, 100, 30))
	m, cmd := press(m, " ", "enter")
	if m.search.running || cmd != nil || !m.search.ran {
		t.Errorf("blank query: search = %+v, cmd %v; want the snapshot listed with nothing running", m.search, cmd != nil)
	}
	if want, _ := capHits(m.snap.hits); !slices.Equal(hitPaths(m), pathsOf(want)) || m.search.total != len(m.snap.hits) {
		t.Errorf("list %v total %d, want the snapshot %v of %d", hitPaths(m), m.search.total, pathsOf(want), len(m.snap.hits))
	}
	if m.focus != focusList {
		t.Errorf("focus = %v, want the list", m.focus)
	}
}

// v steps through split, detail and wide layouts and wraps; V steps back. The list shows unless the
// layout is detail only; the preview shows in every layout, and the focus is never on a hidden pane.
func TestLayoutCycle(t *testing.T) {
	_, m := search(t, onFixture(t, 200, 40), "deploy")
	for _, step := range []struct {
		key    string
		layout layoutMode
		focus  focusTarget
	}{{"v", layoutDetail, focusDetail}, {"v", layoutWide, focusDetail}, {"v", layoutSplit, focusDetail}, {"V", layoutWide, focusDetail}} {
		m, _ = press(m, step.key)
		if m.layout != step.layout || m.focus != step.focus {
			t.Fatalf("after %s: layout = %v, focus = %v, want %v, %v", step.key, m.layout, m.focus, step.layout, step.focus)
		}
		out := m.View()
		hasDetail := strings.Contains(out, "Preview")
		hasList := strings.Contains(out, "Results")
		if !hasDetail || hasList != (step.layout != layoutDetail) {
			t.Errorf("layout %v: detail shown = %v, list shown = %v:\n%s", step.layout, hasDetail, hasList, out)
		}
	}
}

// pgdn and pgup scroll a detail pane taller than the screen; a new cursor position resets it.
func TestDetailScrolls(t *testing.T) {
	_, m := search(t, onFixture(t, 100, 12), "deploy")
	if len(m.detailRows(m.detailTextWidth())) <= 6 {
		t.Fatal("detail pane fits the small terminal: the test proves nothing")
	}
	m, _ = press(m, "pgdn")
	if m.search.detailScroll == 0 {
		t.Fatal("pgdn did not scroll the detail pane")
	}
	m, _ = press(m, "pgup")
	if m.search.detailScroll != 0 {
		t.Errorf("pgup: scroll = %d, want 0", m.search.detailScroll)
	}
	m, _ = press(m, "pgdn", "j")
	if m.search.detailScroll != 0 {
		t.Errorf("a new hit keeps the scroll %d, want 0", m.search.detailScroll)
	}
}

// The header names the command center inside the query field, where ? types.
func TestQueryFieldHeaderHintsCommandCenter(t *testing.T) {
	out := strings.ReplaceAll(ansi.Strip(sized(t, nil).View()), nbsp, " ")
	if !strings.Contains(out, "ctrl+k commands · ctrl+c quit now") || !strings.Contains(out, "esc back") {
		t.Errorf("view lacks the command center or esc hint inside the query field:\n%s", out)
	}
}

// Every pane of the search screen carries its title on the top border; the query field has its own
// frame, in focusBorder while it has the focus and in the pane border colour otherwise.
func TestSearchPanesAreTitledAndQueryFramed(t *testing.T) {
	m := onFixture(t, 120, 30)
	focused := m.queryBox(118)
	if plain := ansi.Strip(focused); !strings.Contains(plain, "─ Query ") || !strings.Contains(plain, "╭") || !strings.Contains(plain, "╯") {
		t.Errorf("query field is not a titled rounded box:\n%s", focused)
	}
	focusBorder := lipgloss.NewStyle().Foreground(theme.BorderFocus).Render("╭")
	if !strings.HasPrefix(focused, focusBorder) {
		t.Errorf("focused query border is not BorderFocus: %q", focused)
	}
	m, _ = press(m, "esc")
	if blurred := m.queryBox(118); strings.HasPrefix(blurred, focusBorder) {
		t.Errorf("unfocused query border is still BorderFocus: %q", blurred)
	}
	view := ansi.Strip(m.View())
	for _, title := range []string{"Query", "Results", "Preview"} {
		if !strings.Contains(view, "─ "+title+" ") {
			t.Errorf("no %s pane title:\n%s", title, view)
		}
	}
}

// EARS 1 and 2 of OKFT-brlv: the ranking note never toasts; any other warning toasts once per
// session for the same text.
func TestSearchWarningToastsOncePerText(t *testing.T) {
	answer := func(m model, warnings ...string) model {
		m, _ = m.handleSearchDone(searchDoneMsg{seq: m.search.seq, result: &find.Result{Warnings: warnings}})
		return m
	}
	m := onFixture(t, 100, 30)

	if m = answer(m, find.NoteSemanticOwns); m.toast != nil {
		t.Fatalf("toast = %+v, want none for the ranking note", m.toast)
	}
	if m = answer(m, find.NoteSemanticOwns, "semantic arm skipped"); m.toast == nil || m.toast.title != "semantic arm skipped" || m.toast.context != "" {
		t.Fatalf("toast = %+v, want only the other warning", m.toast)
	}
	m.toast = nil
	if m = answer(m, "semantic arm skipped"); m.toast != nil {
		t.Fatalf("toast = %+v, want none for a repeated text", m.toast)
	}
	if m = answer(m, "another warning"); m.toast == nil || m.toast.title != "another warning" {
		t.Fatalf("toast = %+v, want the new text", m.toast)
	}
}

// The Stale card names the three states: a malformed stale_after is no "no".
func TestPreviewShowsTheStalenessState(t *testing.T) {
	for state, want := range map[string]string{"fresh": "no", "": "no", "stale": "yes", "malformed": "malformed"} {
		if got := previewRow(&bufferEntry{Title: "T", Staleness: state}, "Stale"); got != want {
			t.Errorf("staleness %q: Stale card %q, want %q", state, got, want)
		}
	}
}

// previewRow is the value of the single-line card with the label in the preview, "" when it has
// none. The preview is drawn narrow enough that the cards of a row stack, one per line.
func previewRow(e *bufferEntry, label string) string {
	rows := previewRows(e, nil, cardStackW-1)
	for i, r := range rows {
		if strings.HasPrefix(ansi.Strip(r), "╭─ "+label+" ") && i+1 < len(rows) {
			return strings.TrimSpace(strings.Trim(ansi.Strip(rows[i+1]), "│"))
		}
	}
	return ""
}

// The cells hold the short values only: the lifecycle of the 0.3 verdict stands in cards of its own,
// so no cell is ever cut, at any width.
func TestPreviewShowsTheLifecycleOfThe03Verdict(t *testing.T) {
	long := bufferEntry{Title: "T", Bundle: "handbook", Tier: "unverified", VerifiedBeforeChange: true,
		Status: "deprecated", SupersededBy: "handbook/a/very/long/path/of/the/new/concept.md"}
	for _, w := range []int{100, 40} {
		rows := previewRows(&long, nil, w)
		for _, r := range rows {
			if got := ansi.StringWidth(r); got != w {
				t.Errorf("width %d: line %q is %d cells wide", w, ansi.Strip(r), got)
			}
		}
		text := ansi.Strip(strings.Join(rows, "\n"))
		for _, want := range []string{"─ Tier ", "unverified", "─ Status ", "deprecated", "─ Verified ", "before the last change",
			"─ Superseded by ", "handbook/a/very/long/path/", "concept.md"} {
			if !strings.Contains(text, want) {
				t.Errorf("width %d: preview lacks %q:\n%s", w, want, text)
			}
		}
		if strings.Contains(text, "…") {
			t.Errorf("width %d: a value is cut:\n%s", w, text)
		}
	}
	plain := ansi.Strip(strings.Join(previewRows(&bufferEntry{Title: "T", Tier: "unverified"}, nil, 100), "\n"))
	if strings.Contains(plain, "Verified") || strings.Contains(plain, "Superseded") {
		t.Errorf("a concept without the lifecycle shows its cards:\n%s", plain)
	}
	if got := previewRow(&bufferEntry{Title: "T", Tier: "unverified"}, "Tier"); got != "unverified" {
		t.Errorf("Tier card %q", got)
	}
	for _, c := range []struct {
		e    bufferEntry
		want string
	}{
		{bufferEntry{Title: "T", Status: "deprecated", SupersededBy: "handbook/new.md"}, "deprecated"},
		{bufferEntry{Title: "T", Status: "maybe-later", SupersededBy: "x.md"}, "maybe-later"},
		{bufferEntry{Title: "T"}, "-"},
	} {
		if got := previewRow(&c.e, "Status"); got != c.want {
			t.Errorf("%+v: Status card %q, want %q", c.e, got, c.want)
		}
	}
}

// Wide, the cells stand two by two; below cardStackW they stack, as in the glossary. No bundle
// shows a dash in the head card.
func TestPreviewCellsStandTwoByTwo(t *testing.T) {
	cardsOn := func(w int, label string) int {
		n := 0
		for _, r := range previewRows(&bufferEntry{Title: "T"}, nil, w) {
			n += strings.Count(ansi.Strip(r), "╭─ "+label+" ")
		}
		return n
	}
	for _, w := range []int{100, cardStackW, cardStackW - 1} {
		rows := previewRows(&bufferEntry{Title: "T"}, nil, w)
		var tops []string
		for _, r := range rows {
			if l := ansi.Strip(r); strings.Count(l, "╭") == 2 {
				tops = append(tops, l)
			}
		}
		if wide := w >= cardStackW; wide != (len(tops) == 2) {
			t.Errorf("width %d: %d lines with two cards, want two exactly when side by side:\n%s", w, len(tops), ansi.Strip(strings.Join(rows, "\n")))
		}
		if strings.Count(ansi.Strip(strings.Join(rows, "\n")), "╭") < 6 || cardsOn(w, "Tier") != 1 {
			t.Errorf("width %d: cells missing", w)
		}
	}
	if head := ansi.Strip(previewRows(&bufferEntry{Title: "T"}, nil, 80)[1]); !strings.Contains(head, "T · -") {
		t.Errorf("head card %q lacks the dash for the bundle", head)
	}
}

// A deprecated status shows in the Warn text role, any other status plain.
func TestPreviewShowsDeprecatedInTheWarnRole(t *testing.T) {
	warn := func(status string) bool {
		for _, r := range previewRows(&bufferEntry{Title: "T", Status: status}, nil, cardStackW-1) {
			if strings.Contains(ansi.Strip(r), status) {
				return strings.Contains(r, theme.WarnText.Render(status))
			}
		}
		return false
	}
	if !warn("deprecated") || warn("maybe-later") {
		t.Errorf("deprecated in Warn = %v, other status in Warn = %v, want true and false", warn("deprecated"), warn("maybe-later"))
	}
}

func TestListRowMarksADeprecatedConcept(t *testing.T) {
	plain := ansi.Strip(listRow("  ", "Old tool", "Guide · handbook", false, 60))
	badge := ansi.Strip(listRow("  ", "Old tool", "Guide · handbook", true, 60))
	if strings.Contains(plain, "[deprecated]") || !strings.Contains(badge, "Old tool [deprecated]") {
		t.Errorf("rows %q and %q", plain, badge)
	}
	if ansi.StringWidth(plain) != ansi.StringWidth(badge) {
		t.Errorf("the badge changes the row width: %d and %d", ansi.StringWidth(plain), ansi.StringWidth(badge))
	}
	for _, meta := range []string{"Guide · handbook", ""} {
		long := ansi.Strip(listRow("  ", strings.Repeat("x", 80), meta, true, 60))
		if !strings.Contains(long, "[deprecated]") || ansi.StringWidth(long) > 60 {
			t.Errorf("long title row with meta %q: %q", meta, long)
		}
	}
}

// Without meta (search and buffer, D126) the title takes the whole row: a title that a meta column
// would cut stands in full, and no type or bundle follows it.
func TestListRowWithoutMetaGivesTheTitleTheRow(t *testing.T) {
	title := "ANSI-sichere Breiten, Truncation und Zwei-Pass-Wrap"
	if row := ansi.Strip(listRow("  ", title, "", false, 60)); row != "  "+title {
		t.Errorf("row %q, want the whole title and nothing after it", row)
	}
	if row := ansi.Strip(listRow("  ", title, "Convention · software-patterns", false, 60)); strings.Contains(row, title) {
		t.Errorf("row %q: with meta the title should be cut", row)
	}
}

func TestEntryCarriesTheLifecycleOfTheHit(t *testing.T) {
	e := previewOf(find.Hit{Status: "deprecated", SupersededBy: "a/b.md", VerifiedBeforeChange: true})
	if e.Status != "deprecated" || e.SupersededBy != "a/b.md" || !e.VerifiedBeforeChange {
		t.Errorf("entry %+v", e)
	}
}

// The status menu lists the spec values, then every other value the root holds, raw.
func TestStatusMenuListsTheValuesOfTheRoot(t *testing.T) {
	all, err := find.List(fixtureRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	opts, err := loadOptions(fixtureRoot(t), all)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"draft", "stable", "deprecated", "active", "maybe-later", "obsolete", "todo"}
	if got := opts[fieldStatus]; !slices.Equal(got, want) {
		t.Errorf("status menu = %v, want %v", got, want)
	}
}
