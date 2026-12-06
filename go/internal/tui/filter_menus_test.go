package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	longBundle = "an-extremely-long-bundle-name-beyond-the-forty-four-column-modal"
	longTag    = "a-really-long-tag-name-for-wrapping-checks-in-the-menu-box-yes-very-long"
	fitTag     = "a-tag-that-fits-the-medium-box-yet-is-wider-than-the-footer" // 60 wide: beyond the footer hint, within modalMedium
)

// longRoot is the golden fixture plus a bundle with a long name whose concept carries a long tag
// and the tag zebra-tag.
func longRoot(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	dir := filepath.Join(root, longBundle)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	page := "---\ntype: Rule\ntitle: Long\ndescription: long bundle\ntags:\n  - zebra-tag\n  - " + longTag + "\n---\n\n# Long\n"
	if err := os.WriteFile(filepath.Join(dir, "long.md"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// fitRoot is the golden fixture plus a concept with the one tag fitTag.
func fitRoot(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	dir := filepath.Join(root, "fit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	page := "---\ntype: Rule\ntitle: Fit\ndescription: fit\ntags:\n  - " + fitTag + "\n---\n\n# Fit\n"
	if err := os.WriteFile(filepath.Join(dir, "fit.md"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func modelOn(t *testing.T, root string, w, h int) model {
	t.Helper()
	t.Setenv("VOYAGE_API_KEY", "")
	next, _ := newModel(root, defaultSettings(), nil).Update(tea.WindowSizeMsg{Width: w, Height: h})
	return withSnapshot(t, next.(model))
}

// openMenu opens the value menu of field from the list.
func openMenu(t *testing.T, m model, field filterField) model {
	t.Helper()
	m, _ = press(m, "esc", "f")
	for range int(field) {
		m, _ = press(m, "l")
	}
	m, _ = press(m, "enter")
	if m.overlay != overlayFilterMenu {
		t.Fatalf("field %v: overlay = %v, want its menu", field, m.overlay)
	}
	return m
}

// lineWith is the screen line that holds s, "" when none does.
func lineWith(view, s string) string {
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(ansi.Strip(l), s) {
			return l
		}
	}
	return ""
}

// EARS 1: the box fits its longest option, so the name is on one line, but never grows beyond
// modalMedium: a longer value ends in an ellipsis, on a wide terminal as on a narrow one.
func TestFilterMenuFitsTheLongestOption(t *testing.T) {
	stateHome(t)
	root := longRoot(t)
	wide := openMenu(t, modelOn(t, fitRoot(t), 200, 40), fieldTag)
	if lineWith(wide.View(), fitTag) == "" {
		t.Errorf("the tag that fits is not on one line:\n%s", wide.View())
	}
	longest := 0
	for _, o := range wide.filters.options[fieldTag] {
		longest = max(longest, lipgloss.Width(o))
	}
	if longest < len(fitTag) || longest >= int(modalMedium)-6 {
		t.Fatalf("longest tag is %d wide, want fitTag's %d or more and below the cap", longest, len(fitTag))
	}
	if w, want := lipgloss.Width(wide.filterMenuBox()), longest+6+4; w != want {
		t.Errorf("box width = %d, want the longest option plus chrome = %d", w, want)
	}
	// A menu of short options stays narrow.
	if w := lipgloss.Width(openMenu(t, modelOn(t, root, 200, 40), fieldStatus).filterMenuBox()); w >= 60 {
		t.Errorf("status menu width = %d, want a narrow box", w)
	}

	// A value longer than modalMedium: the box stops at modalMedium (plus its frame), the name is cut.
	capped := openMenu(t, modelOn(t, root, 200, 40), fieldTag)
	if w, want := lipgloss.Width(capped.filterMenuBox()), int(modalMedium)+2; w != want {
		t.Errorf("box width = %d on 200 columns, want modalMedium plus frame = %d", w, want)
	}
	if box := capped.filterMenuBox(); strings.Contains(box, longTag) || !strings.Contains(lineWith(box, "a-really-long"), "…") {
		t.Errorf("a value beyond modalMedium is not cut with an ellipsis:\n%s", box)
	}

	narrow := openMenu(t, modelOn(t, root, 60, 40), fieldBundle)
	box := narrow.filterMenuBox()
	if w := lipgloss.Width(box); w > 58 {
		t.Errorf("box width = %d on 60 columns, want at most the terminal width minus margin", w)
	}
	row := lineWith(narrow.View(), "an-extremely")
	if !strings.Contains(row, "…") || strings.Contains(narrow.View(), "column-modal") {
		t.Errorf("a long option is not cut with an ellipsis:\n%s", narrow.View())
	}
	if got := strings.Count(box, "\n"); got > 10 { // title, hint and five rows plus frame: no wrapped row
		t.Errorf("box has %d lines, want an unwrapped menu of 4 bundles:\n%s", got+1, box)
	}
}

// Printable keys type into the always-visible query line and list the fuzzy matches; esc clears
// the query, a second esc closes the menu. Letters that are keys elsewhere type too.
func TestFilterMenuTypesTheQuery(t *testing.T) {
	stateHome(t)
	m := openMenu(t, modelOn(t, longRoot(t), 200, 40), fieldTag)
	all := len(m.filters.visible())
	if all < 3 {
		t.Fatalf("tag menu = %v, want the fixture tags", m.filters.options[fieldTag])
	}
	if view := ansi.Strip(m.filterMenuBox()); lineWith(view, "/ ") == "" || !strings.Contains(view, "type to filter") {
		t.Errorf("an empty menu query shows no query line with its hint:\n%s", view)
	}
	m, _ = press(m, "zbra")
	if got := m.filters.visible(); !slices.Equal(got, []string{"zebra-tag"}) {
		t.Errorf("tags matching zbra = %v, want [zebra-tag]", got)
	}
	view := ansi.Strip(m.filterMenuBox()) // the screen behind shows the tags of the focused hit
	if lineWith(view, "/ zbra") == "" || lineWith(view, "zebra-tag") == "" || strings.Contains(view, "food") {
		t.Errorf("the menu shows no query line or does not list only the matches:\n%s", view)
	}
	// x, X, j, k and / are keys elsewhere; here they type and choose nothing.
	m, _ = press(m, "x", "k", "X", "j", "/")
	if got := m.filters.search.query; got != "zbraxkXj/" || len(m.filters.selected[fieldTag]) != 0 {
		t.Errorf("query = %q, tags = %v; want the keys typed, nothing chosen", got, m.filters.selected[fieldTag])
	}
	for range 5 {
		m, _ = pressKey(m, tea.KeyBackspace)
	}
	if got := m.filters.search.query; got != "zbra" {
		t.Errorf("after five backspaces query = %q, want zbra", got)
	}
	m, _ = press(m, "esc")
	if m.filters.search.query != "" || m.overlay != overlayFilterMenu || len(m.filters.visible()) != all {
		t.Errorf("first esc: query = %q, overlay = %v, visible = %d; want a cleared query in the open menu", m.filters.search.query, m.overlay, len(m.filters.visible()))
	}
	if m, _ = press(m, "esc"); m.overlay != overlayNone {
		t.Errorf("second esc: overlay = %v, want the menu closed", m.overlay)
	}
}

// The Tag menu on the fixture narrows to the tags that fuzzy-match what is typed; enter flips the
// first match, esc closes the menu with that tag chosen.
func TestValueMenuFiltersAsYouType(t *testing.T) {
	stateHome(t)
	m := openMenu(t, modelOn(t, fixtureRoot(t), 200, 40), fieldTag)
	options := m.filters.options[fieldTag]
	want := slices.DeleteFunc(slices.Clone(options), func(o string) bool { return !fuzzyMatch("so", o) })
	if len(want) == 0 || len(want) == len(options) {
		t.Fatalf("tags %v, matching so %v: the test proves nothing", options, want)
	}
	m, _ = press(m, "so")
	if got := m.filters.visible(); !slices.Equal(got, want) {
		t.Fatalf("visible after typing so = %v, want %v", got, want)
	}
	m, _ = press(m, "enter")
	if got := m.filters.selected[fieldTag]; !slices.Equal(got, want[:1]) {
		t.Errorf("enter chose %v, want the first match %v", got, want[:1])
	}
	m, _ = press(m, "esc", "esc")
	if m.overlay != overlayNone || !slices.Equal(m.filters.selected[fieldTag], want[:1]) {
		t.Errorf("overlay = %v, chosen %v; want the menu closed with %v chosen", m.overlay, m.filters.selected[fieldTag], want[:1])
	}
}

// Space and enter flip the option under the cursor of the filtered list; ctrl+x clears every
// filter.
func TestFilterMenuTogglesTheFilteredOption(t *testing.T) {
	stateHome(t)
	for _, k := range []string{" ", "enter"} {
		m := openMenu(t, modelOn(t, longRoot(t), 200, 40), fieldTag)
		if m.filters.options[fieldTag][0] == "zebra-tag" {
			t.Fatal("the test needs zebra-tag not first in the menu")
		}
		m, _ = press(m, "zebra", k)
		if got := m.filters.selected[fieldTag]; !slices.Equal(got, []string{"zebra-tag"}) {
			t.Errorf("%q in the filtered menu chose %v, want [zebra-tag]", k, got)
		}
		m, _ = press(m, k)
		if got := m.filters.selected[fieldTag]; len(got) != 0 {
			t.Errorf("%q twice left %v, want the choice flipped back", k, got)
		}
	}
	// With no match nothing happens and nothing panics.
	m := openMenu(t, modelOn(t, longRoot(t), 200, 40), fieldTag)
	m, _ = press(m, "qqqqqq", " ", "enter")
	if len(m.filters.selected[fieldTag]) != 0 {
		t.Errorf("a menu without a match chose %v", m.filters.selected[fieldTag])
	}
	// The cursor walks the filtered list.
	m = openMenu(t, modelOn(t, longRoot(t), 200, 40), fieldTag)
	m, _ = press(m, "tag")
	m, _ = pressKey(m, tea.KeyDown)
	m, _ = press(m, " ")
	vis := m.filters.visible()
	if len(vis) < 2 || !slices.Equal(m.filters.selected[fieldTag], []string{vis[1]}) {
		t.Errorf("down then space chose %v, want the second match of %v", m.filters.selected[fieldTag], vis)
	}
	// ctrl+x drops every chosen value, whatever the query shows.
	m, _ = pressKey(m, tea.KeyCtrlX)
	if got := m.filters.selected[fieldTag]; len(got) != 0 {
		t.Errorf("ctrl+x left %v chosen, want none", got)
	}
}

// Space toggles the root under the cursor as enter does, typing narrows the roots, and in the path
// field space and / type.
func TestRootMenuSpaceSelectsAndTypingNarrows(t *testing.T) {
	stateHome(t)
	configured := filepath.Join(t.TempDir(), "zqxv-root")
	if err := os.CopyFS(configured, os.DirFS(filepath.Join("..", "..", "..", "tests", "catalogue"))); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, "root = \""+configured+"\"\n")
	m := onFixture(t, 250, 40)
	menu, _ := press(m, "esc", "f", "enter")
	i := slices.Index(menu.rootMenu.roots, configured)
	if i < 0 {
		t.Fatalf("root menu = %v, lacks the configured root", menu.rootMenu.roots)
	}
	for range i {
		menu, _ = pressKey(menu, tea.KeyDown)
	}
	picked, _ := press(menu, " ")
	if !slices.Equal(picked.rootMenu.selected, []string{m.root, configured}) || picked.overlay != overlayRoot {
		t.Errorf("space: selected = %v, overlay = %v; want %q added, the menu open", picked.rootMenu.selected, picked.overlay, configured)
	}
	if picked, _ = onlyNewRoots(t, picked); picked.root != configured || picked.overlay != overlayNone {
		t.Errorf("esc: root = %q, overlay = %v; want %q chosen", picked.root, picked.overlay, configured)
	}

	// Typing narrows the list; the cursor starts on the first match.
	narrowed, _ := press(menu, "zqxv")
	if got := narrowed.rootMenu.visible(); !slices.Equal(got, []string{configured}) {
		t.Errorf("roots matching the configured one = %v, want only it", got)
	}
	if view := ansi.Strip(narrowed.View()); lineWith(view, "/ "+"zqxv") == "" {
		t.Errorf("the root menu shows no query line:\n%s", view)
	}
	narrowed, _ = press(narrowed, " ")
	if !slices.Contains(narrowed.rootMenu.selected, configured) {
		t.Errorf("space on the filtered list: selected = %v, want %q in it", narrowed.rootMenu.selected, configured)
	}
	if cleared, _ := press(menu, "zzz", "esc"); cleared.overlay != overlayRoot || cleared.rootMenu.search.query != "" {
		t.Errorf("esc on a query: overlay = %v, query = %q; want it cleared, menu open", cleared.overlay, cleared.rootMenu.search.query)
	}

	// In the path field space and / are text.
	field, _ := press(m, "esc", "f", "enter")
	for range len(field.rootMenu.roots) {
		field, _ = pressKey(field, tea.KeyDown)
	}
	field, _ = press(field, "/", " ", "a")
	if got := field.rootMenu.input.Value(); got != "/ a" || field.overlay != overlayRoot {
		t.Errorf("path field = %q, overlay = %v; want the keys typed", got, field.overlay)
	}
}

// The box keeps its width while a query is typed, and a long query is cut instead of wrapped.
func TestFilterMenuWidthIsStableWhileSearching(t *testing.T) {
	stateHome(t)
	m := openMenu(t, modelOn(t, longRoot(t), 200, 40), fieldStatus)
	before := lipgloss.Width(m.filterMenuBox())
	m, _ = press(m, "d")
	if after := lipgloss.Width(m.filterMenuBox()); after != before {
		t.Errorf("box width = %d after typing, want the %d of the empty query", after, before)
	}
	m, _ = press(m, strings.Repeat("d", 120))
	box := m.filterMenuBox()
	if w := lipgloss.Width(box); w != before {
		t.Errorf("box width = %d with a long query, want %d", w, before)
	}
	if lines := strings.Count(box, "\n") + 1; lines != 6 { // frame, title, hint, query, no match, frame
		t.Errorf("box has %d lines with a long query, want 6 (the query wrapped):\n%s", lines, box)
	}
}
