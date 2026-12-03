package tui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// cardsRegister is ownRegister with every field of the term Alpha filled, for the card frames.
var cardsRegister = strings.Replace(ownRegister,
	`{"id":"a001","kind":"term","name":"Alpha","summary":"First letter.","status":"approved"}`,
	`{"id":"a001","kind":"term","name":"Alpha","summary":"First letter of the Greek alphabet, the start of every list.","status":"approved","language_neutral":true,`+
		`"aliases":[{"name":"Alef","lang":"he"},{"name":"A"}],"avoid":["Alfa","first"],`+
		`"description":"Alpha opens the alphabet. It stands for the beginning in many phrases, and it names the first version of a program before beta. The letter came from the Phoenician aleph.",`+
		`"references":[{"type":"source","target":"greek.alphabet"},{"type":"see","target":"latin.a"}]}`, 1)

// cardLabels are the labels of the cards in the order they stand, at width w (stacked below 80).
func cardLabels(m model, w int) []string {
	var out []string
	for _, l := range m.glossaryCards(w, 1000) {
		for _, seg := range strings.Split(ansi.Strip(l), "╭─ ")[1:] {
			label, _, _ := strings.Cut(seg, " ─")
			out = append(out, label)
		}
	}
	return out
}

// The head card carries the kind badge right before its corner, for every kind of node.
func TestGlossaryHeadCardCarriesTheKindBadge(t *testing.T) {
	m := glossaryModel(t)
	for _, c := range []struct {
		path  []string
		badge string
	}{
		{nil, " project "},
		{[]string{"Basics"}, " collection "},
		{[]string{"Basics", "Alpha"}, " term "},
		{[]string{"Basics", "Shared"}, " reference "},
		{[]string{"Extcol"}, " reference "},
	} {
		top := walkTo(t, m, c.path...).glossaryCards(60, 30)[0]
		if !strings.HasPrefix(top, "╭─ Name · Handle ") || !strings.HasSuffix(top, c.badge+" ─╮") || lipgloss.Width(top) != 60 {
			t.Errorf("head card of %v = %q, want the badge %q before the corner at width 60", c.path, top, c.badge)
		}
	}
}

// The cards of a term stand in the lif order, an own term without an origin card; a term reference
// heads with `reference to <handle>`, ends with its origin and never reads as owned.
func TestGlossaryTermCardsOrder(t *testing.T) {
	m := glossaryModel(t)
	own := []string{"Name · Handle", "Status", "Language-neutral", "Part of", "Aliases", "Avoid", "Summary", "Description", "Relations", "References"}
	if got := cardLabels(walkTo(t, m, "Basics", "Alpha"), 79); !slices.Equal(got, own) {
		t.Errorf("cards of Alpha = %q, want %q", got, own)
	}
	ref := walkTo(t, m, "Basics", "Shared")
	if got := cardLabels(ref, 79); !slices.Equal(got, append(own, "Origin")) {
		t.Errorf("cards of Shared = %q, want %q", got, append(own, "Origin"))
	}
	d := detailText(ref)
	if !strings.Contains(d, "Shared · reference to ext.trm.shared#e001") || strings.Contains(d, "owned") || strings.Contains(d, "origin own") {
		t.Errorf("detail of the term reference:\n%s", d)
	}
}

// Project, collection and collection reference show only their own cards.
func TestGlossaryOtherNodesShowTheirOwnCards(t *testing.T) {
	m := glossaryModel(t)
	for _, c := range []struct {
		path []string
		want []string
	}{
		{nil, []string{"Name · Handle", "Terms", "Collections", "References", "Register"}},
		{[]string{"Basics"}, []string{"Name · Handle", "Form", "Terms", "Summary", "Description", "Members"}},
		{[]string{"Extcol"}, []string{"Name · Handle", "Terms", "Origin"}},
	} {
		if got := cardLabels(walkTo(t, m, c.path...), 79); !slices.Equal(got, c.want) {
			t.Errorf("cards of %v = %q, want %q", c.path, got, c.want)
		}
	}
}

// Part of is the number of the collections and the first of them; several values in a row card join
// with " · ", a text card holds one value per line.
func TestGlossaryRowAndTextCardValues(t *testing.T) {
	m := glossaryOn(t, glossaryFixture(t, cardsRegister))
	d := detailText(walkTo(t, m, "Basics", "Alpha"))
	for _, want := range []string{"Part of\n2 · Basics", "Aliases\nAlef (he) · A", "Avoid\nAlfa · first", "Language-neutral\nyes",
		"Collections Basics\nOuter", "References · 2 (u)\ngreek.alphabet source\nlatin.a see", "Relations (p) (o)\n"} {
		if !strings.Contains(d, want) {
			t.Errorf("detail of Alpha lacks %q:\n%s", want, d)
		}
	}
	if d := detailText(walkTo(t, m, "Hierarchy (all terms)", "Gamma")); !strings.Contains(d, "Part of\n-") {
		t.Errorf("a term in no collection is part of something:\n%s", d)
	}
}

// Below 80 columns the cards of a row stack one per line; from 80 on they stand side by side.
func TestGlossaryRowCardsStackBelow80Columns(t *testing.T) {
	m := walkTo(t, glossaryModel(t), "Basics", "Alpha")
	statusLine := func(w int) string {
		for _, l := range m.glossaryCards(w, 1000) {
			if strings.Contains(l, "╭─ Status ") {
				return l
			}
		}
		t.Fatalf("no Status card at width %d", w)
		return ""
	}
	if l := statusLine(79); strings.Contains(l, "Language-neutral") {
		t.Errorf("at 79 columns the row does not stack: %q", l)
	}
	if l := statusLine(80); !strings.Contains(l, "Language-neutral") || !strings.Contains(l, "Part of") {
		t.Errorf("at 80 columns the row stacks: %q", l)
	}
}

// The description is cut to the lines the other cards leave, with "…"; the cards after it stay.
func TestGlossaryDescriptionCutToTheRest(t *testing.T) {
	m := walkTo(t, glossaryOn(t, glossaryFixture(t, cardsRegister)), "Basics", "Alpha")
	full := m.glossaryCards(40, 1000)
	h := len(full) - 2
	cut := m.glossaryCards(40, h)
	if len(cut) != h {
		t.Fatalf("cards are %d lines in a pane of %d", len(cut), h)
	}
	text := ansi.Strip(strings.Join(cut, "\n"))
	if !strings.Contains(text, "…") || !strings.Contains(text, "╭─ References") {
		t.Errorf("description not cut to the rest:\n%s", text)
	}
	if text := ansi.Strip(strings.Join(full, "\n")); strings.Contains(text, "…") {
		t.Errorf("a description that fits is cut:\n%s", text)
	}
}

// R11: the cards of a project, a term, a collection and a term reference in colour, on a pane wide
// enough for rows side by side, in the light and the dark theme.
func TestGlossaryCardGoldens(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	defer defaultSettings().apply()
	for _, flavour := range []string{"latte", "mocha"} {
		Settings{Theme: flavour, Accent: defaultSettings().Accent}.apply()
		root := glossaryFixture(t, cardsRegister)
		for name, path := range map[string][]string{
			"project": nil, "term": {"Basics", "Alpha"}, "collection": {"Basics"}, "termref": {"Basics", "Shared"},
		} {
			// a fresh model each: the open nodes are a map that walkTo shares between copies
			next, _ := glossaryOn(t, root).Update(tea.WindowSizeMsg{Width: 200, Height: 50})
			assertGolden(t, "glossary-cards-"+name+"-"+flavour, walkTo(t, next.(model), path...))
		}
	}
}

// When the other cards alone overflow the pane (stacked rows at the golden size), the description
// stays whole: the pane scrolls, a cut would only hide text.
func TestGlossaryDescriptionStaysWholeWhenCardsOverflow(t *testing.T) {
	m := walkTo(t, glossaryOn(t, glossaryFixture(t, cardsRegister)), "Basics", "Alpha")
	dw, innerH := m.glossaryDetailSize()
	cards := m.glossaryCards(dw, innerH+2)
	text := ansi.Strip(strings.Join(cards, "\n"))
	if len(cards) <= innerH+2 || strings.Contains(text, "…") || !strings.Contains(text, "aleph.") {
		t.Errorf("%d card lines in a pane of %d; description cut:\n%s", len(cards), innerH+2, text)
	}
}

// ctrl+d scrolls the detail pane to its last card at the width the glossary screen draws, whatever
// layout the search screen left behind.
func TestGlossaryScrollReachesTheLastCard(t *testing.T) {
	m := walkTo(t, glossaryOn(t, glossaryFixture(t, cardsRegister)), "Basics", "Alpha")
	m.layout = layoutDetail // geometry's detail pane is the full width: fewer card lines
	for range 20 {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
		m = next.(model)
	}
	dw, innerH := m.glossaryDetailSize()
	pane := strings.Split(ansi.Strip(m.glossaryDetail(dw, innerH)), "\n")
	if last := pane[len(pane)-1]; !strings.HasPrefix(last, "╰") {
		t.Errorf("after ctrl+d the pane ends in %q, not the bottom of the last card", last)
	}
}

// A long member pointer and a long head name end in "…" instead of a silent cut.
func TestGlossaryLongValuesEndInEllipsis(t *testing.T) {
	long := strings.Repeat("Longname", 12)
	own := strings.ReplaceAll(ownRegister, `"name":"Alpha"`, `"name":"`+long+`"`)
	m := glossaryOn(t, glossaryFixture(t, own))
	members := ansi.Strip(strings.Join(walkTo(t, m, "Basics").glossaryCards(60, 1000), "\n"))
	if !strings.Contains(members, "demo.trm.longname") || !strings.Contains(members, "…") {
		t.Errorf("a long member pointer is cut without …:\n%s", members)
	}
	if head := ansi.Strip(walkTo(t, m, "Basics", long).glossaryCards(60, 1000)[1]); !strings.Contains(head, "…") {
		t.Errorf("a long name in the head card is cut without …: %q", head)
	}
}
