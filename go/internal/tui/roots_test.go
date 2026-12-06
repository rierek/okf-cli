package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/rierek/okf-cli/go/internal/find"
)

// A second root added in the root menu joins the search: the header says +1, the hits of both
// roots mix by rank, and the preview names the root of the hit.
func TestSearchAcrossTwoRoots(t *testing.T) {
	stateHome(t)
	a, b := fixtureRoot(t), fixtureRoot(t)
	m := modelOn(t, a, 250, 40)
	m, _ = press(m, "esc", "f", "enter")
	for range len(m.rootMenu.roots) {
		m, _ = pressKey(m, tea.KeyDown)
	}
	m, _ = press(m, b)
	m, _ = pressKey(m, tea.KeyEnter)
	m, cmd := pressKey(m, tea.KeyEsc)
	m = settle(t, m, cmd)
	if !slices.Equal(m.roots, []string{a, b}) || m.root != a {
		t.Fatalf("roots = %v, root = %q; want [%s %s], %s", m.roots, m.root, a, b, a)
	}
	if head := ansi.Strip(m.header(m.width - 2)); !strings.Contains(head, " +1") {
		t.Errorf("the header does not count the second root: %q", head)
	}

	const query = "ownership"
	want := cliPaths(t, a, query)
	if len(want) == 0 {
		t.Fatalf("no hit of %q in the fixture", query)
	}
	m, _ = press(m, "/")
	_, m = search(t, m, query)
	// Rank 0 of a, rank 0 of b, rank 1 of a, ...: every concept twice, once under each root.
	if len(m.search.hits) != 2*len(want) {
		t.Fatalf("hits = %v, want each of %v twice", hitPaths(m), want)
	}
	for i, h := range m.search.hits {
		root := []string{a, b}[i%2]
		if h.Path != want[i/2] || !strings.HasPrefix(h.Abs, root+string(filepath.Separator)) {
			t.Errorf("hit %d = %s (%s), want %s under %s", i, h.Path, h.Abs, want[i/2], root)
		}
	}

	for i, root := range []string{a, b} {
		rows := m.moveCursor(i).detailRows(200)
		at := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(ansi.Strip(r), "─ Root ") })
		if at < 0 || at+1 == len(rows) || !strings.Contains(ansi.Strip(rows[at+1]), tildePath(root)+" ") {
			t.Errorf("the preview of hit %d names no Root card with %s:\n%s", i, root, ansi.Strip(strings.Join(rows, "\n")))
		}
	}
}

// The only selected root cannot be turned off.
func TestRootMenuKeepsOneRoot(t *testing.T) {
	stateHome(t)
	m := onFixture(t, 250, 40)
	root := m.root
	m, _ = press(m, "esc", "f", "enter", " ")
	if m.toast == nil || m.toast.title != "One root stays selected" {
		t.Errorf("toast = %+v, want \"One root stays selected\"", m.toast)
	}
	if !slices.Equal(m.rootMenu.selected, []string{root}) {
		t.Errorf("selected = %v, want [%s]", m.rootMenu.selected, root)
	}
	m, _ = pressKey(m, tea.KeyEsc)
	if !slices.Equal(m.roots, []string{root}) || m.overlay != overlayNone {
		t.Errorf("roots = %v, overlay = %v; want [%s], the menu closed", m.roots, m.overlay, root)
	}
}

func TestMergeByRank(t *testing.T) {
	hits := func(abs ...string) []find.Hit {
		out := make([]find.Hit, len(abs))
		for i, p := range abs {
			out[i] = find.Hit{Abs: p}
		}
		return out
	}
	abs := func(hs []find.Hit) []string {
		var out []string
		for _, h := range hs {
			out = append(out, h.Abs)
		}
		return out
	}
	if got := abs(mergeByRank([][]find.Hit{hits("/a/1", "/a/2", "/a/3"), hits("/b/1")}, 3)); !slices.Equal(got, []string{"/a/1", "/b/1", "/a/2"}) {
		t.Errorf("merge = %v, want [/a/1 /b/1 /a/2]", got)
	}
	if got := abs(mergeByRank([][]find.Hit{hits("/x", "/a/2"), hits("/x", "/b/2")}, 10)); !slices.Equal(got, []string{"/x", "/a/2", "/b/2"}) {
		t.Errorf("merge with a shared hit = %v, want [/x /a/2 /b/2]", got)
	}
}
