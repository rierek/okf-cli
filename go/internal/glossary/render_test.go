package glossary

import (
	"slices"
	"strings"
	"testing"
)

// shelf: Gate > Door (draft) > Latch; Bolt alone; Tool with a German alias. Entrances holds Gate,
// Everything holds Entrances, Latch again and Bolt; Parts is a table that shows names in German.
const shelf = `{"id": "0a01", "kind": "term", "name": "Gate", "aliases": [{"name": "Tor", "lang": "de"}, {"name": "Portal", "lang": "fr"}], "summary": "A checkpoint.", "status": "approved"}
{"id": "0a02", "kind": "term", "name": "Door", "summary": "An opening.", "status": "draft", "parents": ["0a01"]}
{"id": "0a03", "kind": "term", "name": "Latch", "summary": "A fastener | closes.", "status": "approved", "parents": ["0a02"]}
{"id": "0a04", "kind": "term", "name": "bolt", "summary": "A pin.\nTwo lines.", "status": "approved"}
{"id": "0a05", "kind": "term", "name": "Plain", "status": "approved"}
{"id": "1c01", "kind": "collection", "name": "Entrances", "summary": "E.", "members": ["0a01"], "form": "list"}
{"id": "1c02", "kind": "collection", "name": "Everything", "summary": "E.", "members": ["1c01", "0a03", "0a04", "0a05"], "form": "list"}
{"id": "1c03", "kind": "collection", "name": "Parts", "summary": "P.", "members": ["0a01", "0a04"], "form": "table", "names_lang": "de"}
{"id": "1c04", "kind": "collection", "name": "Nothing", "summary": "N.", "members": [], "form": "list"}
`

func shelfSet(t *testing.T, others ...*Register) *Set {
	t.Helper()
	reg, err := Read("demo", []byte(shelf))
	if err != nil {
		t.Fatal(err)
	}
	reg.Declared = true
	return &Set{Own: reg, Others: others}
}

func render(t *testing.T, s *Set, id string) Rendered {
	t.Helper()
	return s.Render(s.Own.ByID(id)[0])
}

func TestRenderListShowsNestedMembersOnceAndOwnDrafts(t *testing.T) {
	got := render(t, shelfSet(t), "1c02")
	// Latch is a member and also reached through Entrances > Gate > Door > Latch; Door is an own draft
	want := "- **bolt** — A pin. Two lines.\n- **Door** — An opening.\n- **Gate** — A checkpoint.\n- **Latch** — A fastener | closes.\n- **Plain**\n"
	if got.Text != want || len(got.Missing) != 0 {
		t.Errorf("list:\n%s\nwant:\n%s", got.Text, want)
	}
}

func TestRenderTableShowsTheNamesInTheLanguageOfTheCollection(t *testing.T) {
	got := render(t, shelfSet(t), "1c03").Text
	// Gate has a de alias, bolt has none: it falls back to the name; the pipe of a cell is escaped
	want := "| Term | Summary | Status |\n| --- | --- | --- |\n" +
		"| **bolt** | A pin. Two lines. | approved |\n" +
		"| **Door** | An opening. | draft |\n" +
		"| **Latch** | A fastener \\| closes. | approved |\n" +
		"| **Tor** | A checkpoint. | approved |\n"
	if got != want {
		t.Errorf("table:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderFallbackListsShownTermsWithoutAnAliasInTheLanguageOfTheCollection(t *testing.T) {
	s := shelfSet(t)
	// Parts shows Gate (alias de), bolt, Door and Latch: the other three fall back
	if got := render(t, s, "1c03").Fallback; !slices.Equal(got, []string{"bolt", "Door", "Latch"}) {
		t.Errorf("fallback %v", got)
	}
	s.Own.ByID("0a02")[0].LanguageNeutral = true
	if got := render(t, s, "1c03").Fallback; !slices.Equal(got, []string{"bolt", "Latch"}) {
		t.Errorf("a language-neutral term is left out: %v", got)
	}
	if got := render(t, s, "1c02").Fallback; got != nil {
		t.Errorf("a collection without names_lang has no fallback: %v", got)
	}
}

func TestRenderEmptyCollection(t *testing.T) {
	if got := render(t, shelfSet(t), "1c04").Text; got != "" {
		t.Errorf("an empty list renders nothing, got %q", got)
	}
}

// the origin register: a draft and an approved term, and a term the own register does not reference
const sharedOrigin = `{"id": "9d01", "kind": "term", "name": "Shared", "summary": "From elsewhere.", "status": "approved"}
{"id": "9d02", "kind": "term", "name": "Secret", "summary": "Not yet.", "status": "draft"}
`

func TestRenderHidesForeignDraftsAndMarksTheOriginOfForeignTerms(t *testing.T) {
	origin, err := Read("other", []byte(sharedOrigin))
	if err != nil {
		t.Fatal(err)
	}
	own, err := Read("demo", []byte(shelf+`{"id": "2e01", "kind": "termref", "target": "other.trm.shared#9d01", "reach": "term"}
{"id": "2e02", "kind": "termref", "target": "other.trm.secret#9d02", "reach": "term"}
{"id": "2e03", "kind": "termref", "target": "other.trm.shared#9d01", "reach": "term"}
{"id": "1c05", "kind": "collection", "name": "Mixed", "summary": "M.", "members": ["2e01", "2e02", "2e03", "0a02"], "form": "list"}
`))
	if err != nil {
		t.Fatal(err)
	}
	got := (&Set{Own: own, Others: []*Register{origin}}).Render(own.ByID("1c05")[0])
	want := "- **Door** — An opening.\n- **Latch** — A fastener | closes.\n- **Shared** _(other)_ — From elsewhere.\n"
	if got.Text != want || len(got.Missing) != 0 {
		t.Errorf("the own draft shows, the foreign draft does not, a twice referenced term shows once:\n%s", got.Text)
	}
	origin.Records[1].Status = StatusApproved
	if !strings.Contains((&Set{Own: own, Others: []*Register{origin}}).Render(own.ByID("1c05")[0]).Text, "**Secret** _(other)_") {
		t.Error("approved in the origin, the term is shown")
	}
}

func TestRenderReportsTheRegistersTheHostDoesNotGive(t *testing.T) {
	own, err := Read("demo", []byte(shelf+`{"id": "2e01", "kind": "termref", "target": "gone.trm.shared#9d01", "reach": "term"}
{"id": "2e02", "kind": "termref", "target": "away.trm.other#9d02", "reach": "term"}
{"id": "1c05", "kind": "collection", "name": "Mixed", "summary": "M.", "members": ["2e01", "2e02", "2e01"], "form": "list"}
`))
	if err != nil {
		t.Fatal(err)
	}
	got := (&Set{Own: own}).Render(own.ByID("1c05")[0])
	if !slices.Equal(got.Missing, []string{"away", "gone"}) || got.Text != "" {
		t.Errorf("missing %v, text %q", got.Missing, got.Text)
	}
}
