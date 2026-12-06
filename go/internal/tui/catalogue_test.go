package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/cursor"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/rierek/okf-cli/go/internal/find"
)

// facetView opens the tags or the types view of a fixture catalogue at 100×30.
func facetView(t *testing.T, key string) model {
	t.Helper()
	m, _ := press(onFixture(t, 100, 30), "esc", key)
	if !m.isFacet() {
		t.Fatalf("key %s: screen %v, want the tags or types view", key, m.screen)
	}
	return m
}

// footerText is the footer hints as plain text.
func footerText(m model) string {
	return strings.ReplaceAll(renderBindings(m.footerBindings()), "\u00a0", " ")
}

func rowNames(m model) []string {
	var names []string
	for _, r := range m.facet().rows {
		names = append(names, r.name)
	}
	return names
}

// The tags view counts the concepts of the snapshot, most used first; its preview lists the
// concepts of the tag under the cursor.
func TestTagsViewListsCountsAndConcepts(t *testing.T) {
	m := facetView(t, "T")
	rows := m.facet().rows
	if len(rows) < 2 {
		t.Fatalf("fixture has %d tags, want at least 2", len(rows))
	}
	if len(rows[0].hits) < len(rows[1].hits) {
		t.Errorf("tags are not ordered by count: %s %d, %s %d", rows[0].name, len(rows[0].hits), rows[1].name, len(rows[1].hits))
	}
	out := m.View()
	if !strings.Contains(out, "Concepts · "+rows[0].name) {
		t.Errorf("the preview lacks its title for %q:\n%s", rows[0].name, out)
	}
	if !strings.Contains(out, m.snap.hits[rows[0].hits[0]].Title) {
		t.Errorf("the preview lacks the concept %q:\n%s", m.snap.hits[rows[0].hits[0]].Title, out)
	}
	down, _ := press(m, "j")
	if !strings.Contains(down.View(), "Concepts · "+rows[1].name) {
		t.Errorf("the preview does not follow the cursor")
	}
}

// Before the snapshot has arrived the list says the catalogue is read; the rows follow with it.
func TestFacetViewWaitsForTheSnapshot(t *testing.T) {
	m, _ := press(unreadFixture(t, 100, 30), "esc", "T")
	if out := m.View(); !strings.Contains(out, "Reading the catalogue…") {
		t.Errorf("no waiting text before the snapshot:\n%s", out)
	}
	if rows := withSnapshot(t, m).facet().rows; len(rows) == 0 {
		t.Error("the snapshot did not fill the tags view")
	}
}

// Typing in the filter field narrows the list at once, with the wildcard match of entryMatch.
func TestFacetLiveFilterNarrowsList(t *testing.T) {
	for _, key := range []string{"T", "Y"} {
		m := facetView(t, key)
		all := rowNames(m)
		pick := all[len(all)-1]
		query := pick[:2] + "*"
		narrowed, _ := press(m, "/", string(query[0]), string(query[1]), "*")
		got := rowNames(narrowed)
		if len(got) == 0 || len(got) > len(all) || !slices.Contains(got, pick) {
			t.Fatalf("%s: filter %q: rows %v of %v, want a non-empty subset with %q", key, query, got, all, pick)
		}
		for _, name := range got {
			if !entryMatch(query, name) {
				t.Errorf("%s: row %q does not match %q", key, name, query)
			}
		}
		if narrowed.facet().cursor != 0 {
			t.Errorf("%s: cursor %d after typing, want 0", key, narrowed.facet().cursor)
		}
		none, _ := press(m, "/", "z", "z", "z", "z")
		if rows := rowNames(none); len(rows) != 0 || !strings.Contains(none.View(), "match.") {
			t.Errorf("%s: filter zzzz: rows %v, want none and a line that says so", key, rows)
		}
	}
}

// enter on a value shows the search with exactly that value as filter: the hits are the concepts
// that carry it and the filter bar shows it.
func TestFacetEnterSetsTheSearchFilter(t *testing.T) {
	for _, c := range []struct {
		key   string
		field filterField
		of    func(find.Hit) []string
	}{
		{"T", fieldTag, func(h find.Hit) []string { return h.Tags }},
		{"Y", fieldType, func(h find.Hit) []string { return []string{h.Type} }},
	} {
		m := facetView(t, c.key)
		m, _ = press(m, "j") // not the first row: the cursor decides
		v := m.facet()
		want := v.rows[v.cursor]
		m, cmd := press(m, "enter")
		m = settle(t, m, cmd)
		if m.screen != screenSearch || m.focus != focusList {
			t.Fatalf("%s: screen %v focus %v, want the search with the focus on the list", c.key, m.screen, m.focus)
		}
		if got := m.filters.selected[c.field]; !slices.Equal(got, []string{want.name}) {
			t.Fatalf("%s: chosen %v, want [%s]", c.key, got, want.name)
		}
		if len(m.search.hits) == 0 {
			t.Fatalf("%s: no hits for %q", c.key, want.name)
		}
		for _, h := range m.search.hits {
			if !slices.Contains(c.of(h), want.name) {
				t.Errorf("%s: hit %q does not carry %q", c.key, h.Title, want.name)
			}
		}
		if out := m.View(); !strings.Contains(out, want.name) {
			t.Errorf("%s: the filter bar lacks %q:\n%s", c.key, want.name, out)
		}
	}
}

// The value replaces the earlier choice of its field; the other fields keep theirs.
func TestFacetApplyKeepsOtherFields(t *testing.T) {
	m := facetView(t, "T")
	m, _ = m.ensureOptions()
	m.filters.selected[fieldStatus] = []string{"draft"}
	m.filters.selected[fieldTag] = []string{m.facet().rows[1].name}
	want := m.facet().rows[0].name
	next, _ := m.applyFacet(fieldTag, want)
	if got := next.filters.selected[fieldTag]; !slices.Equal(got, []string{want}) {
		t.Errorf("tag filter %v, want [%s]", got, want)
	}
	if got := next.filters.selected[fieldStatus]; !slices.Equal(got, []string{"draft"}) {
		t.Errorf("status filter %v, want it kept", got)
	}
}

// A value the where grammar cannot express (it holds both quote kinds) cannot be a filter: a
// warning, the view stays, and the earlier choice of the field stays as it was.
func TestFacetApplyRefusalKeepsTheSelection(t *testing.T) {
	m := facetView(t, "Y")
	m, _ = m.ensureOptions()
	m.filters.selected[fieldType] = []string{"Recipe"}
	next, _ := m.applyFacet(fieldType, `a"b'c`)
	if next.screen != screenTypes || next.toast == nil {
		t.Errorf("screen %v, toast %+v; want the types view and a warning", next.screen, next.toast)
	}
	if got := next.filters.selected[fieldType]; !slices.Equal(got, []string{"Recipe"}) {
		t.Errorf("type filter %v, want [Recipe] kept", got)
	}
}

// A type the concepts use and TYPES.md does not list is a filter value like a tag, and so is any
// type when TYPES.md is missing.
func TestFacetApplyTypeOutsideTypesMd(t *testing.T) {
	m := facetView(t, "Y")
	next, _ := m.applyFacet(fieldType, "Gadget")
	if next.screen != screenSearch || !slices.Equal(next.filters.selected[fieldType], []string{"Gadget"}) {
		t.Errorf("TYPES.md without Gadget: screen %v, chosen %v", next.screen, next.filters.selected[fieldType])
	}

	root := fixtureRoot(t)
	if err := os.Remove(filepath.Join(root, "TYPES.md")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VOYAGE_API_KEY", "")
	sizedModel, _ := newModel(root, defaultSettings(), nil).Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	bare, _ := press(withSnapshot(t, sizedModel.(model)), "esc", "Y")
	if out := bare.View(); !strings.Contains(out, "(missing: TYPES.md)") || !strings.Contains(out, "Recipe") {
		t.Errorf("without TYPES.md the list lacks the note or the used types:\n%s", out)
	}
	done, cmd := press(bare, "enter")
	done = settle(t, done, cmd)
	want := bare.facet().rows[0].name
	if done.screen != screenSearch || !slices.Equal(done.filters.selected[fieldType], []string{want}) || len(done.search.hits) == 0 {
		t.Errorf("without TYPES.md: screen %v, chosen %v, %d hits; want the search filtered by %s", done.screen, done.filters.selected[fieldType], len(done.search.hits), want)
	}
}

// The filter field of the types view also matches the description.
func TestTypesFilterMatchesTheDescription(t *testing.T) {
	m, _ := press(facetView(t, "Y"), "/", "p", "r", "e", "p", "a", "r", "a", "t", "i", "o", "n")
	got := rowNames(m)
	if !slices.Contains(got, "Recipe") || slices.Contains(got, "Note") {
		t.Errorf("rows %v for \"preparation\", want Recipe (Food preparation) and not Note", got)
	}
}

// A new snapshot keeps the cursor on the value it was on, not on the index.
func TestFacetCursorFollowsItsValueAcrossASnapshot(t *testing.T) {
	m, _ := press(facetView(t, "T"), "j")
	name := m.facet().rows[1].name
	hits := slices.Clone(m.snap.hits)
	extra := m.snap.hits[m.facet().rows[1].hits[0]]
	for range len(m.facet().rows[0].hits) {
		hits = append(hits, extra) // the tag now outranks the first
	}
	next, _ := m.Update(snapshotMsg{seq: m.snapSeq, roots: rootsKey([]string{m.root}), hits: hits})
	got := next.(model).facet()
	if got.rows[got.cursor].name != name || got.cursor != 0 {
		t.Errorf("cursor %d on %q, want 0 on %q", got.cursor, got.rows[got.cursor].name, name)
	}
}

// The preview scroll starts at the top again when the layout changes.
func TestLayoutChangeResetsFacetScroll(t *testing.T) {
	m := facetView(t, "T")
	m.tags.scroll, m.types.scroll = 3, 3
	m, _ = press(m, "v")
	if m.tags.scroll != 0 || m.types.scroll != 0 {
		t.Errorf("scroll %d and %d after v, want 0", m.tags.scroll, m.types.scroll)
	}
}

// The preview marks the concepts that are in the buffer.
func TestFacetPreviewMarksBufferedConcepts(t *testing.T) {
	m := facetView(t, "T")
	h := m.snap.hits[m.facet().rows[0].hits[0]]
	if strings.Contains(ansi.Strip(m.View()), "◆") {
		t.Fatal("a mark before anything is buffered")
	}
	m.buf = m.buf.toggle(entryOf(h))
	if !strings.Contains(ansi.Strip(m.View()), "◆ "+h.Title) {
		t.Errorf("the preview lacks the buffer mark on %q:\n%s", h.Title, m.View())
	}
}

// esc steps out of the filter field, then drops the text, then leaves the view; the focused preview
// first returns to the list.
func TestFacetEscLadder(t *testing.T) {
	m := facetView(t, "T")
	all := len(m.facet().rows)
	typed, _ := press(m, "/", "z", "z", "z")
	if len(typed.facet().rows) != 0 || typed.focus != focusQuery {
		t.Fatalf("setup: rows %d, focus %v", len(typed.facet().rows), typed.focus)
	}
	step, _ := press(typed, "esc")
	if step.facet().input.Value() != "" || len(step.facet().rows) != all || step.focus != focusList || step.screen != screenTags {
		t.Errorf("esc in the field: text %q, rows %d of %d, focus %v, screen %v", step.facet().input.Value(), len(step.facet().rows), all, step.focus, step.screen)
	}
	// enter in the field moves to the list and keeps the text; the text then goes with the second esc
	kept, _ := press(typed, "backspace", "backspace", "backspace", "t", "enter")
	if kept.focus != focusList || kept.facet().input.Value() != "t" {
		t.Fatalf("enter in the field: focus %v, text %q", kept.focus, kept.facet().input.Value())
	}
	if step, _ = press(kept, "tab", "esc"); step.focus != focusList || step.facet().input.Value() != "t" {
		t.Errorf("esc in the preview: focus %v, text %q, want the list and the text", step.focus, step.facet().input.Value())
	}
	if step, _ = press(kept, "esc"); step.screen != screenTags || step.facet().input.Value() != "" || len(step.facet().rows) != all {
		t.Errorf("esc on the list: screen %v, text %q, rows %d, want the view with no text", step.screen, step.facet().input.Value(), len(step.facet().rows))
	}
	if step, _ = press(step, "esc"); step.screen != screenSearch {
		t.Errorf("esc with no text: screen %v, want the search", step.screen)
	}
}

// The footer names only the keys that act: enter and the cursor keys need a row.
func TestFacetFooterNamesEffectiveKeys(t *testing.T) {
	m := facetView(t, "T")
	has := func(m model, name string) bool {
		return strings.Contains(footerText(m), name)
	}
	if !has(m, "filter search") || !has(m, "back") {
		t.Errorf("footer of the list: %q", footerText(m))
	}
	empty, _ := press(m, "/", "z", "z", "z", "z", "enter")
	if has(empty, "filter search") || has(empty, "down") {
		t.Errorf("footer with no row names enter or down: %q", footerText(empty))
	}
	field, _ := press(m, "/")
	if has(field, "filter search") || has(field, "next layout") {
		t.Errorf("footer in the filter field names a list key: %q", footerText(field))
	}
}

func TestFacetGoldens(t *testing.T) {
	for _, c := range []struct {
		name   string
		screen screenKind
	}{{"tags", screenTags}, {"types", screenTypes}} {
		fixture := fixtureRoot(t)
		hits, err := find.List(fixture, nil)
		if err != nil {
			t.Fatal(err)
		}
		m := sized(t, nil)
		m.root, m.roots = fixture, []string{fixture}
		m.snap = snapshot{hits: hits, loaded: true}
		m, _ = m.showView(c.screen)
		m.root, m.roots = testRoot, []string{testRoot} // the header shows testRoot, not the temporary directory
		assertGolden(t, c.name, m)
	}
}

// A cursor blink reaches the filter field of the tags and the types view: the field blinks on,
// and the search field of another screen is not the one that answers.
func TestFacetFieldGetsTheCursorBlink(t *testing.T) {
	for _, key := range []string{"T", "Y"} {
		m, _ := press(facetView(t, key), "/")
		if _, cmd := m.Update(cursor.Blink()); cmd == nil {
			t.Errorf("%s: the blink of the focused filter field schedules no next blink", key)
		}
	}
}
