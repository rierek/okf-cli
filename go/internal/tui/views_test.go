package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

var viewKeys = []struct {
	key    string
	screen screenKind
}{{"S", screenSearch}, {"L", screenGlossary}, {"T", screenTags}, {"Y", screenTypes}, {"B", screenBuffer}}

// From each of the five views every view key reaches its view. A focus in the detail pane does not
// leak into the target, the layout stays, and the key of the shown view does nothing.
func TestViewKeysSwitchFromEveryView(t *testing.T) {
	base := onFixture(t, 100, 30)
	for _, from := range viewKeys {
		src, _ := base.showView(from.screen)
		src, _ = press(src, "tab") // the list is focused: tab reaches the preview
		if src.focus != focusDetail {
			t.Fatalf("%v: tab: focus %v, want the preview", from.screen, src.focus)
		}
		for _, to := range viewKeys {
			got, _ := press(src, to.key)
			switch {
			case got.screen != to.screen:
				t.Errorf("%v, key %s: screen %v, want %v", from.screen, to.key, got.screen, to.screen)
			case from.screen == to.screen && got.focus != src.focus:
				t.Errorf("%v, key %s on the shown view: focus %v, want it unchanged", from.screen, to.key, got.focus)
			case from.screen != to.screen && got.focus != focusList:
				t.Errorf("%v, key %s: focus %v, want the list", from.screen, to.key, got.focus)
			}
			if got.inInput() {
				t.Errorf("%v, key %s: the focus sits in a text input", from.screen, to.key)
			}
		}
	}
}

// The layout holds across the view keys; a view without a list takes the focus into its detail pane.
func TestViewKeysKeepTheLayout(t *testing.T) {
	m, _ := press(onFixture(t, 100, 30), "esc", "S", "v")
	if m.layout != layoutDetail {
		t.Fatalf("layout %d, want detail", m.layout)
	}
	for _, to := range []struct {
		key   string
		focus focusTarget
	}{{"L", focusDetail}, {"B", focusDetail}, {"T", focusDetail}, {"Y", focusDetail}, {"S", focusDetail}} {
		if m, _ = press(m, to.key); m.layout != layoutDetail || m.focus != to.focus {
			t.Errorf("key %s: layout %d focus %v, want detail layout and focus %v", to.key, m.layout, m.focus, to.focus)
		}
	}
}

// The view keys are text in the query fields and inert in the filter bar.
func TestViewKeysAreInertInInputs(t *testing.T) {
	m := onFixture(t, 100, 30)
	if got, _ := press(m, "S", "T"); got.screen != screenSearch || got.query.Value() != "ST" {
		t.Errorf("query field: screen %v, text %q", got.screen, got.query.Value())
	}
	if got, _ := press(m, "esc", "f", "T"); got.screen != screenSearch || got.focus != focusFilter {
		t.Errorf("filter bar: screen %v focus %v", got.screen, got.focus)
	}
	g, _ := press(m, "esc", "L", "/", "T")
	if g.screen != screenGlossary || g.gloss.input.Value() != "T" {
		t.Errorf("glossary query: screen %v, text %q", g.screen, g.gloss.input.Value())
	}
}

// esc steps out of the screen from the inside: query field, filter bar or preview, query and
// filters, the view; it does nothing at the search screen without either.
func TestEscLadder(t *testing.T) {
	state := func(m model) string {
		return fmt.Sprintf("%v/%v/%q/%q", m.screen, m.focus, m.query.Value(), m.search.asked)
	}
	want := func(f focusTarget, query, asked string) string {
		return fmt.Sprintf("%v/%v/%q/%q", screenSearch, f, query, asked)
	}
	base := onFixture(t, 100, 30)
	typed, _ := press(base, "x")
	found := feedHits(t)
	cases := []struct {
		name  string
		start model
		keys  []string
		want  []string
	}{
		{"query field", typed, []string{"esc"}, []string{want(focusList, "", "")}},
		{"preview, query, nothing", found, []string{"tab", "esc", "esc", "esc"},
			[]string{want(focusDetail, "deploy", "deploy"), want(focusList, "deploy", "deploy"), want(focusList, "", ""), want(focusList, "", "")}},
		{"filter bar", found, []string{"f", "esc"}, []string{want(focusFilter, "deploy", "deploy"), want(focusList, "deploy", "deploy")}},
	}
	for _, c := range cases {
		m := c.start
		for i, k := range c.keys {
			if m, _ = press(m, k); state(m) != c.want[i] {
				t.Errorf("%s: step %d (%s): state %s, want %s", c.name, i+1, k, state(m), c.want[i])
			}
		}
	}

	// view without a query: esc leaves it for the search screen
	for _, to := range viewKeys[1:] {
		m, _ := press(onFixture(t, 100, 30), "esc", to.key, "esc")
		if m.screen != screenSearch {
			t.Errorf("%v: esc: screen %v, want the search screen", to.screen, m.screen)
		}
	}
	// glossary: a query goes before the view
	g, _ := press(glossaryModel(t), "/", "third", "enter", "esc")
	if g.screen != screenGlossary || g.gloss.f != (gFilter{}) || g.gloss.input.Value() != "" {
		t.Errorf("glossary esc #1: screen %v, filter %+v", g.screen, g.gloss.f)
	}
	if g, _ = press(g, "esc"); g.screen != screenSearch {
		t.Errorf("glossary esc #2: screen %v, want the search screen", g.screen)
	}
	// preview of a view with a list: esc goes to the list first
	b, _ := press(onFixture(t, 100, 30), "esc", "B", "tab", "esc")
	if b.screen != screenBuffer || b.focus != focusList {
		t.Errorf("buffer preview: screen %v focus %v, want the buffer list", b.screen, b.focus)
	}
}

// At the search screen with nothing to drop esc does nothing, except that it ends a sticky toast.
func TestEscAtRootIsNoop(t *testing.T) {
	m, _ := press(onFixture(t, 100, 30), "esc")
	before := fmt.Sprint(m.screen, m.focus, m.layout)
	m, _ = press(m, "esc")
	if fmt.Sprint(m.screen, m.focus, m.layout) != before {
		t.Errorf("esc at the root changed the state: %v", m.screen)
	}
	m, _ = m.showToast(toastWarn, "Sticky", "", true)
	if m, _ = press(m, "esc"); m.toast != nil {
		t.Errorf("esc left the sticky toast %+v", m.toast)
	}
	// a query goes before the toast
	m, _ = m.showToast(toastWarn, "Sticky", "", true)
	m, _ = press(m, "/", "abc", "enter", "esc")
	if m.toast == nil {
		t.Fatal("the toast ended with a query step left")
	}
	if m, _ = press(m, "esc"); m.toast != nil {
		t.Error("the toast stays after the last step")
	}
}

// The footer names esc as Back only when it has a step; shows the keys that act in the focus.
func TestFooterFollowsTheEscLadderAndFocus(t *testing.T) {
	has := func(m model, name string) bool {
		for _, b := range m.footerBindings() {
			if b.Help().Desc == name {
				return true
			}
		}
		return false
	}
	m, _ := press(onFixture(t, 100, 30), "esc")
	if has(m, keys.Back.Help().Desc) || has(m, keys.ViewBuffer.Help().Desc) {
		t.Error("search root footer shows back or the buffer view key")
	}
	if !has(feedHits(t), keys.Back.Help().Desc) {
		t.Error("footer lacks back above a query")
	}
	if f, _ := press(m, "f"); has(f, keys.Down.Help().Desc) || has(f, keys.LayoutNext.Help().Desc) {
		t.Error("filter footer shows keys that do not act there")
	}
	// glossary: the detail pane of a node without card fields has no field to edit
	g := glossaryModel(t)
	g, _ = press(g, "g")
	for range 8 {
		if g.focus != focusDetail {
			g, _ = press(g, "tab")
		}
	}
	if g.focus != focusDetail {
		t.Fatalf("focus %v, want the detail pane", g.focus)
	}
	if has(g, keys.CardEdit.Help().Desc) || !has(g, keys.LayoutNext.Help().Desc) {
		t.Errorf("pane stop footer: %v", g.footerBindings())
	}
	// buffer view with entries fits one line at 100 columns
	b := addHits(t, feedHits(t), 0, 1)
	b, _ = press(b, "B")
	if w := ansi.StringWidth(renderBindings(b.footerBindings())); w > 98 {
		t.Errorf("buffer footer is %d cells wide, want at most 98", w)
	}
}

// feedHits is the search screen at 100×30 with hits for "deploy".
func feedHits(t *testing.T) model {
	t.Helper()
	_, m := search(t, onFixture(t, 100, 30), "deploy")
	return m
}

// Under the detail layout the hidden tree keeps its cursor and its open nodes: g and G jump between
// the card fields, h and l do nothing on a node without card fields.
func TestHiddenTreeStaysPutInDetailFocus(t *testing.T) {
	m, _ := press(layoutModel(t), "v")
	fields := m.detailFields()
	if m.focus != focusDetail || len(fields) < 2 {
		t.Fatalf("focus %v, fields %v: the test needs a card field focus", m.focus, fields)
	}
	cursor := m.gloss.cursor
	if m, _ = press(m, "G"); m.gloss.field != fields[len(fields)-1] || m.gloss.cursor != cursor {
		t.Errorf("G: field %q cursor %d, want the last field %q and cursor %d", m.gloss.field, m.gloss.cursor, fields[len(fields)-1], cursor)
	}
	if m, _ = press(m, "g"); m.gloss.field != fields[0] || m.gloss.cursor != cursor {
		t.Errorf("g: field %q cursor %d, want the first field %q and cursor %d", m.gloss.field, m.gloss.cursor, fields[0], cursor)
	}

	root, _ := press(layoutModel(t), "g", "v") // the root has no card fields: the pane is the stop
	rows := len(root.gloss.rows)
	if root, _ = press(root, "h"); len(root.gloss.rows) != rows {
		t.Errorf("h closed the hidden root node: %d rows, want %d", len(root.gloss.rows), rows)
	}
	if root, _ = press(root, "l", "enter"); len(root.gloss.rows) != rows {
		t.Errorf("l or enter changed the hidden node: %d rows, want %d", len(root.gloss.rows), rows)
	}
}

// A wrapped footer keeps the separator at the end of a line: at no width does a line start with
// "·", and no line is wider than the footer.
func TestFooterNeverStartsALineWithTheSeparator(t *testing.T) {
	hint := renderBindings(feedHits(t).footerBindings())
	for w := 30; w <= 200; w++ {
		for i, line := range strings.Split(ansi.Strip(footer(hint, w)), "\n") {
			if strings.HasPrefix(strings.TrimLeft(line, " \u00a0"), "·") {
				t.Errorf("width %d, line %d starts with the separator: %q", w, i+1, line)
			}
			if ansi.StringWidth(line) > w {
				t.Errorf("width %d, line %d is %d cells wide: %q", w, i+1, ansi.StringWidth(line), line)
			}
		}
	}
}
