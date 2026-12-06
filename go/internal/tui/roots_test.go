package tui

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/rierek/okf-cli/go/internal/find"
	"github.com/rierek/okf-cli/go/internal/fts"
	"github.com/rierek/okf-cli/go/internal/pytext"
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
	if got := abs(mergeByRank([][]find.Hit{hits("/a/1", "/a/2", "/a/3"), hits("/b/1")})); !slices.Equal(got, []string{"/a/1", "/b/1", "/a/2", "/a/3"}) {
		t.Errorf("merge = %v, want [/a/1 /b/1 /a/2 /a/3]", got)
	}
	if got := abs(mergeByRank([][]find.Hit{hits("/x", "/a/2"), hits("/x", "/b/2")})); !slices.Equal(got, []string{"/x", "/a/2", "/b/2"}) {
		t.Errorf("merge with a shared hit = %v, want [/x /a/2 /b/2]", got)
	}
}

// modelOnRoots is a model with roots selected and their snapshot read.
func modelOnRoots(t *testing.T, roots []string, w, h int) model {
	t.Helper()
	m, _ := modelOn(t, roots[0], w, h).enterRoots(roots)
	return withSnapshot(t, m)
}

// brokenRoot is a catalogue whose .okf.toml cannot be read: every search and listing in it fails.
func brokenRoot(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	if err := os.WriteFile(filepath.Join(root, ".okf.toml"), []byte("= broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// cardTitles are the titles of the cards of preview rows, top down.
func cardTitles(rows []string) []string {
	var titles []string
	re := regexp.MustCompile(`^╭─ (.+?) ─`)
	for _, r := range rows {
		if sub := re.FindStringSubmatch(ansi.Strip(r)); sub != nil {
			titles = append(titles, sub[1])
		}
	}
	return titles
}

// One root: the preview has no Root card. Two roots: the Root card stands directly before Path.
func TestPreviewRootCard(t *testing.T) {
	stateHome(t)
	a, b := fixtureRoot(t), fixtureRoot(t)
	one := modelOn(t, a, 250, 40)
	if titles := cardTitles(one.detailRows(200)); len(titles) == 0 || slices.Contains(titles, "Root") {
		t.Errorf("one root: cards %v, want some and no Root", titles)
	}
	two := modelOnRoots(t, []string{a, b}, 250, 40)
	titles := cardTitles(two.detailRows(200))
	if i := slices.Index(titles, "Root"); i < 0 || i+1 == len(titles) || titles[i+1] != "Path" {
		t.Errorf("two roots: cards %v, want Root directly before Path", titles)
	}
	two, _ = press(two, "esc")
	two = addHits(t, two, 0)
	if titles := cardTitles(two.bufferPreviewRows(200)); !slices.Contains(titles, "Root") {
		t.Errorf("two roots: buffer preview cards %v, want a Root card", titles)
	}
}

// A root that fails is a warning while another answers, and the error when none does: for the
// snapshot and for a search.
func TestFailingRootIsAWarningUnlessAllFail(t *testing.T) {
	stateHome(t)
	a, bad, bad2 := fixtureRoot(t), brokenRoot(t), brokenRoot(t)
	want, err := find.List(a, nil)
	if err != nil {
		t.Fatal(err)
	}

	snap := loadSnapshot([]string{a, bad}, 1)().(snapshotMsg)
	if snap.err != nil || !slices.Equal(pathsOf(snap.hits), pathsOf(want)) {
		t.Errorf("snapshot of a and a broken root: err %v, hits %v; want a's %v", snap.err, pathsOf(snap.hits), pathsOf(want))
	}
	if len(snap.warnings) != 1 || !strings.HasPrefix(snap.warnings[0], "reading "+tildePath(bad)+" failed: ") {
		t.Errorf("snapshot warnings = %q, want the broken root named", snap.warnings)
	}
	if all := loadSnapshot([]string{bad, bad2}, 1)().(snapshotMsg); all.err == nil || all.hits != nil || !strings.HasPrefix(all.err.Error(), tildePath(bad)+": ") {
		t.Errorf("snapshot of two broken roots: err %v, hits %d; want the first root's error", all.err, len(all.hits))
	}

	m := modelOnRoots(t, []string{a, bad}, 250, 40)
	if m.toast == nil || m.toast.kind != toastWarn || !strings.Contains(m.toast.title, tildePath(bad)) || len(m.search.hits) == 0 {
		t.Errorf("snapshot on screen: toast %+v, hits %d; want a warning naming the broken root and hits", m.toast, len(m.search.hits))
	}
	m.toast = nil
	_, m = search(t, m, "ownership")
	if got, want := hitPaths(m), cliPaths(t, a, "ownership"); len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("search with a broken root: hits %v, want a's %v", got, want)
	}
	if m.toast == nil || m.toast.kind != toastWarn || !strings.Contains(m.toast.title+" · "+m.toast.context, "search in "+tildePath(bad)+" failed: ") {
		t.Errorf("search with a broken root: toast %+v, want the failure as a warning", m.toast)
	}

	m = modelOnRoots(t, []string{bad, bad2}, 250, 40)
	m.toast = nil
	_, m = search(t, m, "ownership")
	if m.toast == nil || m.toast.kind != toastError || m.toast.title != "Search failed" || len(m.search.hits) != 0 {
		t.Errorf("search in two broken roots: toast %+v, hits %d; want the error", m.toast, len(m.search.hits))
	}
}

// The dot of an index shows the worst state of the selected roots, whatever their order.
func TestCheckIndexShowsTheWorstRoot(t *testing.T) {
	built, absent := fixtureRoot(t), fixtureRoot(t)
	if _, err := fts.Refresh(built); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		roots []string
		want  indexState
	}{
		{[]string{built}, indexCurrent},
		{[]string{built, absent}, indexAbsent},
		{[]string{absent, built}, indexAbsent},
	} {
		msg := checkIndex(c.roots, indexLexical)().(indexCheckedMsg)
		if msg.err != nil || msg.state != c.want || msg.roots != rootsKey(c.roots) {
			t.Errorf("%d roots, built first %v: state %v err %v, want %v", len(c.roots), c.roots[0] == built, msg.state, msg.err, c.want)
		}
	}
}

// A stale root makes the dot stale; a root whose check fails names itself in the error.
func TestCheckIndexStaleAndFailingRoot(t *testing.T) {
	built, stale, broken := fixtureRoot(t), fixtureRoot(t), fixtureRoot(t)
	for _, r := range []string{built, stale, broken} {
		if _, err := fts.Refresh(r); err != nil {
			t.Fatal(err)
		}
	}
	extra := "---\ntype: Rule\ndescription: Extra\n---\n\n# Extra\n"
	if err := os.WriteFile(filepath.Join(stale, "kc-gov", "extra.md"), []byte(extra), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, ".okf.toml"), []byte("= broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg := checkIndex([]string{built, stale}, indexLexical)().(indexCheckedMsg); msg.err != nil || msg.state != indexStale {
		t.Errorf("a current and a stale root: state %v err %v, want stale", msg.state, msg.err)
	}
	if msg := checkIndex([]string{built, broken}, indexLexical)().(indexCheckedMsg); msg.err == nil || !strings.HasPrefix(msg.err.Error(), tildePath(broken)+": ") {
		t.Errorf("a current and a broken root: err %v, want it prefixed with %s", msg.err, tildePath(broken))
	}
}

// The menus and the Types view offer the union of the selected roots: a bundle or a type only the
// second root has shows; a type both register keeps the description of the first.
func TestOptionsAndTypesUnionOverRoots(t *testing.T) {
	stateHome(t)
	a, b := fixtureRoot(t), fixtureRoot(t)
	if err := os.RemoveAll(filepath.Join(a, "recipes")); err != nil {
		t.Fatal(err)
	}
	types, err := os.ReadFile(filepath.Join(b, "TYPES.md"))
	if err != nil {
		t.Fatal(err)
	}
	types = []byte(strings.Replace(string(types), "An explained idea", "Another meaning", 1) + "| `Zeta` | Only in b |\n")
	if err := os.WriteFile(filepath.Join(b, "TYPES.md"), types, 0o644); err != nil {
		t.Fatal(err)
	}
	bad := brokenRoot(t)
	if _, err := loadOptions([]string{a, bad}, nil); err == nil || !strings.HasPrefix(err.Error(), tildePath(bad)+": ") {
		t.Errorf("options of a and a broken root: err %v, want it prefixed with %s", err, tildePath(bad))
	}
	only, err := loadOptions([]string{a}, nil)
	if err != nil || slices.Contains(only[fieldBundle], "recipes") || slices.Contains(only[fieldType], "Zeta") {
		t.Fatalf("options of a: %v %v, err %v; want no recipes, no Zeta", only[fieldBundle], only[fieldType], err)
	}
	both, err := loadOptions([]string{a, b}, nil)
	if err != nil || !slices.Contains(both[fieldBundle], "recipes") || !slices.Contains(both[fieldBundle], "handbook") ||
		!slices.Contains(both[fieldType], "Zeta") || !slices.Contains(both[fieldType], "Concept") {
		t.Errorf("options of a and b: bundles %v types %v, err %v; want the union", both[fieldBundle], both[fieldType], err)
	}

	m, _ := modelOnRoots(t, []string{a, b}, 250, 40).showView(screenTypes)
	desc := map[string][]string{}
	for _, d := range m.types.typeDefs {
		desc[d.Name] = append(desc[d.Name], d.Description)
	}
	if !slices.Equal(desc["Concept"], []string{"An explained idea"}) || !slices.Equal(desc["Zeta"], []string{"Only in b"}) {
		t.Errorf("types view of a and b: %v; want Concept once with a's text and Zeta from b", desc)
	}
}

// The snapshot of several roots is one list in title order; a concept two roots share (a linked
// root) is listed once. A listing under a filter orders and counts the same way.
func TestSnapshotUnionOverRoots(t *testing.T) {
	stateHome(t)
	a, b := fixtureRoot(t), fixtureRoot(t)
	soup := filepath.Join(b, "recipes", "soup.md") // in b the soup sorts first, so title order is no rank order
	page, err := os.ReadFile(soup)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(soup, []byte(strings.Replace(string(page), "title: Soup", "title: Aaa soup", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}
	want, err := find.List(a, nil)
	if err != nil {
		t.Fatal(err)
	}
	byTitle := func(x, y find.Hit) int {
		return strings.Compare(pytext.Casefold(x.Title), pytext.Casefold(y.Title))
	}
	if got := loadSnapshot([]string{a, link}, 1)().(snapshotMsg).hits; !slices.Equal(pathsOf(got), pathsOf(want)) {
		t.Errorf("snapshot of a and a link to it = %v, want a's %v once", pathsOf(got), pathsOf(want))
	}
	got := loadSnapshot([]string{a, b}, 1)().(snapshotMsg).hits
	if len(got) != 2*len(want) || !slices.IsSortedFunc(got, byTitle) {
		t.Fatalf("snapshot of a and b: %d hits, sorted %v; want %d in title order", len(got), slices.IsSortedFunc(got, byTitle), 2*len(want))
	}
	if got[0].Abs != soup || !strings.HasPrefix(got[1].Abs, a+"/") || !strings.HasPrefix(got[2].Abs, b+"/") || got[1].Path != got[2].Path {
		t.Errorf("first three hits %s, %s, %s; want b's soup, then the same concept of a and of b", got[0].Abs, got[1].Abs, got[2].Abs)
	}

	listed := func(roots []string) model {
		m := modelOnRoots(t, roots, 250, 40)
		m.filters.selected[fieldBundle] = []string{"recipes"}
		m, cmd := m.runSearch("", false)
		return settle(t, m, cmd)
	}
	one := listed([]string{a})
	if one.search.total == 0 {
		t.Fatal("no recipe listed in a")
	}
	if linked := listed([]string{a, link}); linked.search.total != one.search.total || !slices.Equal(hitPaths(linked), hitPaths(one)) {
		t.Errorf("listing of a and its link: total %d hits %v, want %d %v", linked.search.total, hitPaths(linked), one.search.total, hitPaths(one))
	}
	// b's soup first, then every concept of a followed by the same one of b (b's soup already shown).
	wantPaths := []string{"recipes/soup"}
	for _, p := range hitPaths(one) {
		wantPaths = append(wantPaths, p)
		if p != "recipes/soup" {
			wantPaths = append(wantPaths, p)
		}
	}
	if two := listed([]string{a, b}); two.search.total != 2*one.search.total || !slices.Equal(hitPaths(two), wantPaths) ||
		!strings.HasPrefix(two.search.hits[0].Abs, b+"/") {
		t.Errorf("listing of a and b: total %d, hits %v; want %d, %v with b's soup first", two.search.total, hitPaths(two), 2*one.search.total, wantPaths)
	}
}

// A root cell too narrow for the path cuts the path and keeps the count of the other roots.
func TestRootCellKeepsTheCount(t *testing.T) {
	stateHome(t)
	m := modelOnRoots(t, []string{longRoot(t), fixtureRoot(t)}, 250, 40)
	bar := ansi.Strip(m.filterBar(90))
	if !strings.Contains(bar, "…") || !strings.Contains(bar, " +1") {
		t.Errorf("narrow root cell: %q, want the path cut and +1 kept", bar)
	}
}
