package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// stopName names the focus of the glossary view: query, show, registers, list, or the focused card
// field.
func stopName(m model) string {
	switch m.focus {
	case focusQuery:
		return "query"
	case focusFilter:
		return []string{"show", "registers"}[m.gloss.ffield]
	case focusDetail:
		return m.gloss.field
	}
	return "list"
}

// stopsOf steps the focus n times with key k and names each stop.
func stopsOf(m model, k string, n int) []string {
	var out []string
	for range n {
		m, _ = press(m, k)
		out = append(out, stopName(m))
	}
	return out
}

// draftOn is the glossary view with the cursor on the own draft Gamma, every card field open.
func draftOn(t *testing.T) model {
	t.Helper()
	return termOn(t, glossaryFixture(t, ownRegister), "Gamma")
}

// Verification 1: tab runs from the tree through every card field of a draft, then the query field,
// Show, Registers and back to the tree; shift+tab runs backwards; under Own only Registers is no stop.
func TestGlossaryFocusRing(t *testing.T) {
	m := draftOn(t)
	want := []string{"status", "language_neutral", "aliases", "avoid", "summary", "description", "parents",
		"collections", "references", "query", "show", "registers", "list"}
	if got := stopsOf(m, "tab", len(want)); !slices.Equal(got, want) {
		t.Errorf("tab:\n got %q\nwant %q", got, want)
	}
	back := slices.Clone(want[:len(want)-1])
	slices.Reverse(back)
	back = append(back, "list")
	if got := stopsOf(m, "shift+tab", len(back)); !slices.Equal(got, back) {
		t.Errorf("shift+tab:\n got %q\nwant %q", got, back)
	}
	own := pickFilter(m, glossShowField, 1)
	if got := stopsOf(own, "tab", len(want)-1); slices.Contains(got, "registers") || got[len(got)-1] != "list" {
		t.Errorf("tab under Own only: %q", got)
	}
}

// Verification 2: enter on the focused field opens what its card key opens.
func TestGlossaryEnterOnFieldOpensAsItsKey(t *testing.T) {
	m := draftOn(t)
	byKey, _ := press(m, "c")
	byEnter, _ := press(m, "tab", "tab", "tab", "tab", "tab")
	if byEnter.gloss.field != "summary" {
		t.Fatalf("focus on %q, want summary", byEnter.gloss.field)
	}
	byEnter, _ = press(byEnter, "enter")
	if byEnter.overlay != overlayText || byEnter.overlay != byKey.overlay || byEnter.text.title != byKey.text.title {
		t.Errorf("enter: overlay %v %q; c: overlay %v %q", byEnter.overlay, byEnter.text.title, byKey.overlay, byKey.text.title)
	}
}

// Verification 3: the arrows move between the card fields as the cards stand; esc gives the focus
// back to the tree.
func TestGlossaryArrowsMoveBetweenFields(t *testing.T) {
	m, _ := press(draftOn(t), "tab")
	var got []string
	for _, k := range []string{"right", "down", "down"} {
		m, _ = press(m, k)
		got = append(got, m.gloss.field)
	}
	if want := []string{"language_neutral", "avoid", "summary"}; !slices.Equal(got, want) {
		t.Errorf("fields %q, want %q", got, want)
	}
	if m, _ = press(m, "esc"); m.focus != focusList {
		t.Errorf("esc: focus %v, want the tree", m.focus)
	}
}

// Verification 4: an approved term has no Status stop and says why on its card; a save from draft
// to approved moves the focus from Status to the next field.
func TestGlossaryApprovedStatusIsNoStop(t *testing.T) {
	alpha := walkTo(t, glossaryModel(t), "Hierarchy (all terms)", "Alpha")
	if slices.Contains(alpha.detailFields(), "status") {
		t.Errorf("fields of an approved term: %q", alpha.detailFields())
	}
	if pane := ansi.Strip(alpha.glossaryDetail(100, 40)); !strings.Contains(pane, "approved · fixed") {
		t.Errorf("Status card lacks the note:\n%s", pane)
	}
	m := pressWrite(draftOn(t), "tab", "enter", "down", "enter")
	if m.gloss.focused().rec.Status != "approved" {
		t.Fatalf("status %q after the save", m.gloss.focused().rec.Status)
	}
	if m.focus != focusDetail || m.gloss.field != "language_neutral" {
		t.Errorf("focus %v on %q, want language_neutral", m.focus, m.gloss.field)
	}
}

// Verification 5: the filter bar takes f, enter and a menu choice: Own only lists no foreign term
// and shows peach; X resets to All; a is no key any more.
func TestGlossaryFilterBar(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	m := pickFilter(glossaryModel(t), glossShowField, 1)
	var foreign []string
	var walk func(n *gnode)
	walk = func(n *gnode) {
		if n.kind == nodeTerm && n.reg != m.gloss.set.Own {
			foreign = append(foreign, n.label)
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(m.gloss.root)
	if m.gloss.f.show != showOwn || len(foreign) > 0 {
		t.Errorf("show %v lists foreign terms %q", m.gloss.f.show, foreign)
	}
	if bar := m.glossaryFilterBar(100); !strings.Contains(bar, peachText().Render("Own only")) || !hasColour(peachText().Render("x"), "38", string(theme.Signal)) {
		t.Errorf("Own only is not peach: %q", bar)
	}
	if all, _ := press(m, "X"); all.gloss.f.show != showAll {
		t.Errorf("X: show %v", all.gloss.f.show)
	}
	if a, _ := press(glossaryModel(t), "a"); a.gloss.f != (gFilter{}) || a.overlay != overlayNone || a.focus != focusList {
		t.Errorf("a: filter %+v, overlay %v, focus %v", a.gloss.f, a.overlay, a.focus)
	}
}

// Verification 6: an inherited term carries the badge inher. term and ↳ in its row, its Relations
// say (inherited); the view has no Part of and no (indirect).
func TestGlossaryInheritedWording(t *testing.T) {
	m := walkTo(t, glossaryModel(t), "Basics", "Alpha", "Beta")
	n := m.gloss.focused()
	if got := badgeKind(n); got != "inher. term" {
		t.Errorf("badge %q", got)
	}
	if row := m.treeRow(m.gloss.rows[m.gloss.cursor], 100); !strings.Contains(row, "↳ ") {
		t.Errorf("row %q lacks ↳", row)
	}
	if d := detailText(m); !strings.Contains(d, "(inherited)") {
		t.Errorf("Relations lack (inherited):\n%s", d)
	}
	if v := m.View(); strings.Contains(v, "Part of") || strings.Contains(v, "(indirect)") {
		t.Errorf("view holds Part of or (indirect):\n%s", v)
	}
}
