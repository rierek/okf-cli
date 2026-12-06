package tui

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/rierek/okf-cli/go/internal/find"
)

// withSnapshot feeds m the snapshot of its root, as Init's command does.
func withSnapshot(t *testing.T, m model) model {
	t.Helper()
	next, _ := m.Update(loadSnapshot(m.roots, m.snapSeq)())
	return next.(model)
}

func pathsOf(hits []find.Hit) []string {
	var paths []string
	for _, h := range hits {
		paths = append(paths, h.Path)
	}
	return paths
}

// withTag chooses the tag filter, as the menu does, without running the search.
func withTag(t *testing.T, m model, tag string) model {
	t.Helper()
	m, _ = m.ensureOptions()
	m.filters = m.filters.reselect(fieldTag, tag)
	if !slices.Equal(m.filters.selected[fieldTag], []string{tag}) {
		t.Fatalf("tag %q is not a menu value: %v", tag, m.filters.options[fieldTag])
	}
	return m
}

func countTagged(hits []find.Hit, tag string) int {
	n := 0
	for _, h := range hits {
		if slices.Contains(h.Tags, tag) {
			n++
		}
	}
	return n
}

// The snapshot fills the list while no query or filter is set; until it arrives the list says it
// is reading.
func TestSnapshotFillsTheEmptySearch(t *testing.T) {
	m := unreadFixture(t, 120, 30)
	if out := m.View(); !strings.Contains(out, "Reading the catalogue…") {
		t.Errorf("before the snapshot the list does not say it is reading:\n%s", out)
	}
	m = withSnapshot(t, m)
	if !m.snap.loaded || len(m.snap.hits) == 0 {
		t.Fatalf("snapshot = loaded %v, %d hits", m.snap.loaded, len(m.snap.hits))
	}
	if want, total := capHits(m.snap.hits); !slices.Equal(hitPaths(m), pathsOf(want)) || m.search.total != total {
		t.Errorf("list %v total %d, want the snapshot %v of %d", hitPaths(m), m.search.total, pathsOf(want), total)
	}
	if out := m.View(); strings.Contains(out, "Reading the catalogue…") || !strings.Contains(out, m.search.hits[0].Title) {
		t.Errorf("the list does not show the snapshot:\n%s", out)
	}
}

// The list is capped at searchLimit and its title says how many concepts the cap hides.
func TestListTitleSaysHowManyAreHidden(t *testing.T) {
	m := onFixture(t, 120, 30)
	hits := make([]find.Hit, searchLimit+7)
	for i := range hits {
		hits[i] = find.Hit{Path: "b/c" + string(rune('a'+i%26)) + string(rune('a'+i/26)), Title: "Concept"}
	}
	m.snap = snapshot{hits: hits, loaded: true}
	m, _ = m.runSearch("", false)
	if len(m.search.hits) != searchLimit || m.search.total != len(hits) {
		t.Fatalf("hits %d total %d, want %d of %d", len(m.search.hits), m.search.total, searchLimit, len(hits))
	}
	if out := m.View(); !strings.Contains(out, "Results · 50 of 57") {
		t.Errorf("title lacks the count:\n%s", out)
	}
}

// An empty query under a tag filter lists exactly the concepts with the tag.
func TestEmptyQueryWithTagFilterListsTheTaggedConcepts(t *testing.T) {
	m := onFixture(t, 120, 30)
	want := countTagged(m.snap.hits, "ops")
	if want == 0 || want == len(m.snap.hits) {
		t.Fatalf("fixture: %d of %d concepts tagged ops, the test needs a proper subset", want, len(m.snap.hits))
	}
	m, cmd := withTag(t, m, "ops").rerun()
	if cmd == nil || !m.search.running {
		t.Fatal("a filtered list is read off the UI loop")
	}
	m = settle(t, m, cmd)
	if len(m.search.hits) != want || m.search.total != want {
		t.Fatalf("hits %d total %d, want %d", len(m.search.hits), m.search.total, want)
	}
	for _, h := range m.search.hits {
		if !slices.Contains(h.Tags, "ops") {
			t.Errorf("hit %q has tags %v, want ops", h.Path, h.Tags)
		}
	}
}

// Typing starts no search at once; after the pause a search runs for the text and its hits are
// lexical (that no embedding call is made is tested in the find package).
func TestTypingSearchesLexicallyAfterThePause(t *testing.T) {
	m, cmd := press(onFixture(t, 120, 30), "deploy")
	if cmd == nil || m.search.running || m.search.asked != "" {
		t.Fatalf("typing: cmd %v, search %+v; want a timer and no search yet", cmd != nil, m.search)
	}
	next, run := m.Update(liveSearchMsg{typed: m.search.typed, query: "deploy"})
	m = settle(t, next.(model), run)
	if len(m.search.hits) == 0 || m.search.query != "deploy" {
		t.Fatalf("after the pause: query %q, %d hits", m.search.query, len(m.search.hits))
	}
	for _, h := range m.search.hits {
		if h.Provenance != "lexical" {
			t.Errorf("hit %q has provenance %q, want lexical", h.Path, h.Provenance)
		}
	}
	if m.focus != focusQuery {
		t.Errorf("focus = %v: typing keeps the query field", m.focus)
	}
	if m.search.mode != "lexical" || !strings.Contains(ansi.Strip(m.View()), "Results · lexical") {
		t.Errorf("mode = %q: the typing search shows as lexical in the result title", m.search.mode)
	}
}

// Enter runs the hybrid search: the result title says semantic.
func TestEnterSearchShowsSemanticMode(t *testing.T) {
	_, m := search(t, onFixture(t, 120, 30), "deploy")
	if m.search.mode != "semantic" || !strings.Contains(ansi.Strip(m.View()), "Results · semantic") {
		t.Errorf("mode = %q: the enter search shows as semantic in the result title", m.search.mode)
	}
}

// A tick of text that was typed over, or that enter has searched since, starts nothing.
func TestStaleLiveTickStartsNoSearch(t *testing.T) {
	m, _ := press(onFixture(t, 120, 30), "dep")
	old := m.search.typed
	m, _ = press(m, "loy")
	if next, cmd := m.Update(liveSearchMsg{typed: old, query: "dep"}); cmd != nil || next.(model).search.seq != m.search.seq {
		t.Error("a tick of the text before the last key started a search")
	}
	typed := m.search.typed
	m, _ = press(m, "enter")
	seq := m.search.seq
	if next, cmd := m.Update(liveSearchMsg{typed: typed, query: "deployloy"}); cmd != nil || next.(model).search.seq != seq {
		t.Error("a tick after enter started a lexical search over the full one")
	}
}

// esc in the query field shows the empty query: the snapshot, not an empty list.
func TestEscInTheQueryFieldListsTheSnapshot(t *testing.T) {
	_, m := search(t, onFixture(t, 120, 30), "deploy")
	m, _ = press(m, "/", "esc")
	if m.query.Value() != "" || m.focus != focusList || m.search.asked != "" {
		t.Errorf("query %q focus %v asked %q; want an empty query and the list", m.query.Value(), m.focus, m.search.asked)
	}
	if want, _ := capHits(m.snap.hits); !slices.Equal(hitPaths(m), pathsOf(want)) {
		t.Errorf("list %v, want the snapshot %v", hitPaths(m), pathsOf(want))
	}
}

// esc with a confirmed query and a filter drops both and lists the snapshot again.
func TestEscDropsQueryAndFilterAndLists(t *testing.T) {
	m := onFixture(t, 120, 30)
	m = withTag(t, m, "ops")
	_, m = search(t, m, "deploy")
	m, cmd := press(m, "esc") // enter moved the focus to the list: esc takes the query and the filters
	m = settle(t, m, cmd)
	if m.query.Value() != "" || m.filters.active() {
		t.Fatalf("query %q, filters active %v; want both dropped", m.query.Value(), m.filters.active())
	}
	if want, _ := capHits(m.snap.hits); !slices.Equal(hitPaths(m), pathsOf(want)) {
		t.Errorf("list %v, want the snapshot %v", hitPaths(m), pathsOf(want))
	}
}

// A filter menu waits for the snapshot: its tag and status values come from it.
func TestFilterMenuWaitsForTheSnapshot(t *testing.T) {
	m := unreadFixture(t, 120, 30)
	m.focus, m.filters.field = focusFilter, fieldTag
	m, _ = press(m, "enter")
	if m.overlay != overlayNone || m.toast == nil || !strings.Contains(m.toast.title, "Reading the catalogue") {
		t.Fatalf("overlay %v toast %+v; want no menu and a reading toast", m.overlay, m.toast)
	}
	m = withSnapshot(t, m)
	m, _ = press(m, "enter")
	if m.overlay != overlayFilterMenu || len(m.filters.options[fieldTag]) == 0 {
		t.Errorf("overlay %v tags %v; want the tag menu from the snapshot", m.overlay, m.filters.options[fieldTag])
	}
}

// A root switch drops the query, the filters, the list and the toast, and reads the new root; the
// answers of the old root are dropped.
func TestRootSwitchClearsQueryAndFilters(t *testing.T) {
	m := onFixture(t, 120, 30)
	m = withTag(t, m, "ops")
	m, cmd := press(m, "deploy", "enter")
	oldRoot, oldSeq := m.root, m.search.seq
	m, _ = m.showToast(toastInfo, "old", "", false)
	m, load := m.enterRoots([]string{fixtureRoot(t)})
	if m.query.Value() != "" || m.filters.active() || m.search.asked != "" || len(m.search.hits) != 0 || m.toast != nil || m.snap.loaded {
		t.Fatalf("after the switch: query %q filters %v asked %q hits %d toast %v snapshot %v",
			m.query.Value(), m.filters.active(), m.search.asked, len(m.search.hits), m.toast, m.snap.loaded)
	}
	if m.search.running || m.search.seq <= oldSeq {
		t.Errorf("running %v seq %d (was %d): the old answer must be dropped", m.search.running, m.search.seq, oldSeq)
	}
	if got := settle(t, m, cmd); len(got.search.hits) != 0 {
		t.Error("the answer of the old root's search listed hits")
	}
	if next, _ := m.Update(snapshotMsg{seq: m.snapSeq, roots: rootsKey([]string{oldRoot}), hits: []find.Hit{{Path: "x/y"}}}); next.(model).snap.loaded {
		t.Error("the snapshot of the old root was kept")
	}
	m = settle(t, m, load)
	if !m.snap.loaded || len(m.search.hits) == 0 {
		t.Errorf("the new root's snapshot is not listed: loaded %v, %d hits", m.snap.loaded, len(m.search.hits))
	}
}

func TestEntryMatch(t *testing.T) {
	for _, c := range []struct {
		query, text string
		want        bool
	}{
		{"", "anything", true},
		{"BUILD", "Rebuild the index", true},
		{"ild th", "Rebuild the index", true},
		{"bti", "Rebuild the index", false}, // a substring, not a subsequence
		{"re*dex", "Rebuild the index", true},
		{"re*dex", "index rebuild", false},
		{"b?ild", "Rebuild", true},
		{"b?ild", "Bild", false},
		{"?", "", false},
		{"*", "", true},
		{"a*b*c", "xaxxbxcx", true},
		{"a*b*c", "xaxxcxbx", false},
		{"ä?", "Bär", true},
	} {
		if got := entryMatch(c.query, c.text); got != c.want {
			t.Errorf("entryMatch(%q, %q) = %v, want %v", c.query, c.text, got, c.want)
		}
	}
}

// Every change of the glossary query filters the tree at once, without enter.
func TestGlossaryQueryFiltersLive(t *testing.T) {
	m := glossaryModel(t)
	all := childLabels(lastChild(m.gloss.root))
	m, _ = press(m, "/", "third")
	if got := childLabels(lastChild(m.gloss.root)); m.focus != focusQuery || !slices.Equal(got, []string{"Gamma"}) || m.gloss.cursor != 0 {
		t.Fatalf("typed: focus %v children %q cursor %d; want the query field and only Gamma", m.focus, got, m.gloss.cursor)
	}
	m, _ = press(m, "enter")
	if m.focus != focusList || m.gloss.f.query != "third" {
		t.Errorf("enter: focus %v query %q; want the tree focused, the filter kept", m.focus, m.gloss.f.query)
	}
	m, _ = press(m, "/")
	for range "third" {
		m, _ = pressKey(m, tea.KeyBackspace)
	}
	if got := childLabels(lastChild(m.gloss.root)); m.gloss.f.query != "" || !slices.Equal(got, all) || len(all) < 2 {
		t.Errorf("emptied: query %q children %q, want %q", m.gloss.f.query, got, all)
	}
}

// Many `*` in a query take linear time, not exponential: this one took seconds with backtracking
// over every `*`.
func TestEntryMatchManyStarsIsFast(t *testing.T) {
	text := strings.Repeat("a", 200)
	start := time.Now()
	if entryMatch("*a*a*a*a*a*a*a*a*a*a*b", text) || !entryMatch("*a*a*a*a*a*a*a*a*a*a*", text) {
		t.Error("wrong answer for a query of many stars")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
}

// An edit reaches the snapshot: after the edit, esc lists the edited title, and the tag menu offers
// the new tag.
func TestEditedHitReachesTheSnapshot(t *testing.T) {
	m := onFixture(t, 120, 30)
	_, m = search(t, m, "deploy")
	hit := *m.search.focused()
	page := "---\ntype: Runbook\ntitle: Zzz edited title\ndescription: edited\ntags:\n  - newtag\n---\n\n# Zzz\n"
	if err := os.WriteFile(hit.Abs, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	m = feed(m, fileEditedMsg{path: hit.Abs})
	m, _ = press(m, "esc")
	i := slices.IndexFunc(m.search.hits, func(h find.Hit) bool { return h.Abs == hit.Abs })
	if m.search.asked != "" || i < 0 || m.search.hits[i].Title != "Zzz edited title" {
		t.Fatalf("after esc: asked %q, index %d; want the snapshot listing the edited concept", m.search.asked, i)
	}
	if i != len(m.search.hits)-1 && len(m.snap.hits) <= searchLimit && m.search.hits[len(m.search.hits)-1].Abs != hit.Abs {
		t.Errorf("the edited title %q is not in title order: it stands at %d of %d", "Zzz edited title", i, len(m.search.hits))
	}
	m, _ = m.ensureOptions()
	if !slices.Contains(m.filters.options[fieldTag], "newtag") {
		t.Errorf("tag menu %v lacks the new tag", m.filters.options[fieldTag])
	}
}

// A snapshot reload (after `r`) keeps the cursor on the hit it was on, and its detail scroll.
func TestSnapshotReloadKeepsTheCursor(t *testing.T) {
	m := onFixture(t, 120, 30)
	m, _ = press(m, "esc", "j", "j", "j")
	at, scroll := m.search.focused().Abs, 2
	m.search.detailScroll = scroll
	m, load := m.reloadSnapshot()
	m = settle(t, m, load)
	if h := m.search.focused(); h == nil || h.Abs != at || m.search.cursor != 3 || m.search.detailScroll != scroll {
		t.Errorf("cursor %d scroll %d on %v; want the cursor on %s, scroll %d", m.search.cursor, m.search.detailScroll, h, at, scroll)
	}
}

// Two reads of one root cannot overtake each other: the answer of the older is dropped.
func TestOlderSnapshotAnswerIsDropped(t *testing.T) {
	m := onFixture(t, 120, 30)
	m, first := m.reloadSnapshot()
	m, second := m.reloadSnapshot()
	m = settle(t, m, second)
	want := len(m.snap.hits)
	m.snap.hits = m.snap.hits[:1]
	if m = settle(t, m, first); len(m.snap.hits) != 1 || want <= 1 {
		t.Errorf("the older read replaced the snapshot: %d hits, want it kept at 1 (of %d)", len(m.snap.hits), want)
	}
}

// A failed first read says so in the list and in the menus, not "Reading the catalogue…" forever.
func TestSnapshotFailureShowsTheErrorState(t *testing.T) {
	m := unreadFixture(t, 120, 30)
	m = feed(m, snapshotMsg{seq: m.snapSeq, roots: rootsKey([]string{m.root}), err: errors.New("boom")})
	if m.toast == nil || m.toast.title != "Reading the catalogue failed" {
		t.Fatalf("toast %+v", m.toast)
	}
	if out := m.View(); !strings.Contains(out, "Catalogue not read.") || strings.Contains(out, "Reading the catalogue…") {
		t.Errorf("list text after the failure:\n%s", out)
	}
	m.focus, m.filters.field = focusFilter, fieldTag
	m, _ = press(m, "enter")
	if m.overlay != overlayNone || m.toast == nil || m.toast.title != "Catalogue not read" {
		t.Errorf("overlay %v toast %+v; want no menu and the error toast", m.overlay, m.toast)
	}
	m, load := m.reloadSnapshot()
	if m = settle(t, m, load); !m.snap.loaded || m.snap.err != nil {
		t.Errorf("the next read does not recover: %+v", m.snap.err)
	}
}

// A live tick for the text the newest search answers already starts nothing.
func TestLiveTickOfTheAskedQueryStartsNothing(t *testing.T) {
	_, m := search(t, onFixture(t, 120, 30), "deploy")
	seq := m.search.seq
	next, cmd := m.Update(liveSearchMsg{typed: m.search.typed, query: "deploy"})
	if cmd != nil || next.(model).search.seq != seq {
		t.Error("a tick of the asked query started a search")
	}
}
