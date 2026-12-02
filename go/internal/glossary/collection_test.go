package glossary

import (
	"slices"
	"strings"
	"testing"
)

// zoo: Animal > Dog > Puppy, Fish alone. Land holds Dog (table, de); Wild holds Land, Animal and Fish.
const zoo = `{"id": "0001", "kind": "term", "name": "Animal", "summary": "A.", "status": "draft"}
{"id": "0002", "kind": "term", "name": "Dog", "summary": "D.", "status": "draft", "parents": ["0001"]}
{"id": "0003", "kind": "term", "name": "Puppy", "summary": "P.", "status": "draft", "parents": ["0002"]}
{"id": "0004", "kind": "term", "name": "Fish", "summary": "F.", "status": "draft"}
{"id": "00a1", "kind": "collection", "name": "Land", "summary": "L.", "members": ["0002"], "form": "table", "names_lang": "de"}
{"id": "00a2", "kind": "collection", "name": "Wild", "summary": "W.", "members": ["00a1", "0001", "0004"], "form": "list"}
{"id": "00a3", "kind": "collection", "name": "Empty", "summary": "E.", "members": [], "form": "list"}
`

func zooRegister(t *testing.T, data string) *Register {
	t.Helper()
	reg, err := Read("zoo", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	reg.File = "register.jsonl"
	return reg
}

func ids(recs []*Record) []string {
	var out []string
	for _, r := range recs {
		out = append(out, r.ID)
	}
	return out
}

func TestResolveDeduplicatesByIDAndTakesTheOutermostPresentation(t *testing.T) {
	reg := zooRegister(t, zoo)
	wild := reg.resolve(reg.ByID("00a2")[0], nil)
	// Dog and Puppy come through Land and through Animal: once each
	if got := ids(wild.Terms); !slices.Equal(got, []string{"0001", "0002", "0003", "0004"}) {
		t.Errorf("terms %v, want each of the four once", got)
	}
	if wild.Form != "list" || wild.NamesLang != "" {
		t.Errorf("presentation %q/%q: the outer collection sets it, Land's table and de play no part", wild.Form, wild.NamesLang)
	}
	land := reg.resolve(reg.ByID("00a1")[0], nil)
	if land.Form != "table" || land.NamesLang != "de" || !slices.Equal(ids(land.Terms), []string{"0002", "0003"}) {
		t.Errorf("Land on its own: %+v", land)
	}
}

func TestResolveEndsOnACycleWrittenByHand(t *testing.T) {
	reg := zooRegister(t, zoo+`{"id": "00a4", "kind": "collection", "name": "Loop", "summary": "L.", "members": ["00a4", "00a5", "0004"], "form": "list"}
{"id": "00a5", "kind": "collection", "name": "Back", "summary": "B.", "members": ["00a4", "0001"], "form": "list"}
`)
	if got := ids(reg.resolve(reg.ByID("00a4")[0], nil).Terms); !slices.Equal(got, []string{"0001", "0002", "0003", "0004"}) {
		t.Errorf("terms %v", got)
	}
}

func TestCollectionsOfIsComputedFromMembersAndInheritance(t *testing.T) {
	reg := zooRegister(t, zoo)
	set := &Set{Own: reg}
	for id, want := range map[string][]string{
		"0001": {"00a2"},         // member of Wild only
		"0003": {"00a1", "00a2"}, // descendant of Dog, a member of Land; Wild holds Land and Animal
		"0004": {"00a2"},
	} {
		if got := ids(set.CollectionsOf(Hit{Record: reg.ByID(id)[0], Register: reg})); !slices.Equal(got, want) {
			t.Errorf("collections of %s: %v, want %v", id, got, want)
		}
	}
}

func TestSetCollectionsOfAForeignTermRunsThroughTheTermReference(t *testing.T) {
	own := zooRegister(t, `{"id": "00b1", "kind": "termref", "target": "far.trm.cat#c001", "reach": "term"}
{"id": "00b2", "kind": "collection", "name": "Pets", "summary": "P.", "members": ["00b1"], "form": "list"}
`)
	far, err := Read("far", []byte(`{"id": "c001", "kind": "term", "name": "Cat", "summary": "C.", "status": "approved"}`+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	set := &Set{Own: own, Others: []*Register{far}}
	res := set.Lookup("far.trm.cat", false)
	if len(res.Hits) != 1 {
		t.Fatalf("hits %v", res.Hits)
	}
	if got := ids(set.CollectionsOf(res.Hits[0])); !slices.Equal(got, []string{"00b2"}) {
		t.Errorf("collections of the foreign cat: %v", got)
	}
}

func TestAddCollectionKeepsRequiredFieldsAndRefusesBadInput(t *testing.T) {
	reg := zooRegister(t, zoo)
	fixStart(t, 0x5000)
	p := solo(reg).PlanAddCollection(NewCollection{Name: "Wiring", Summary: "How it hangs together.", Form: "table", NamesLang: "de", Members: []string{"Dog", "00a1", "dog"}}, nil)
	if p.Refused() || len(p.Changes) != 1 {
		t.Fatalf("plan %+v", p)
	}
	rec := p.Changes[0].Entry
	if rec.Handle != "zoo.col.wiring" || rec.Kind != KindCollection || rec.Form != "table" || !slices.Equal(rec.Members, []string{"0002", "00a1"}) {
		t.Errorf("record %+v", rec)
	}
	empty := solo(reg).PlanAddCollection(NewCollection{Name: "Nothing", Summary: "S."}, nil)
	if line := empty.Changes[0].Entry.JSON(); !strings.Contains(line, `"members": [], "form": "list"`) {
		t.Errorf("an empty collection keeps the required members and the default form: %s", line)
	}
	for want, in := range map[string]NewCollection{
		`name "land" is taken`: {Name: "land", Summary: "S."}, // the slug of Land
		`form "grid"`:          {Name: "X", Summary: "S.", Form: "grid"},
		`no term, term refer`:  {Name: "X", Summary: "S.", Members: []string{"nobody"}},
		`summary: required`:    {Name: "X"},
		`name: required`:       {Summary: "S."},
	} {
		if p := solo(reg).PlanAddCollection(in, nil); !p.Refused() || !strings.Contains(p.RefusalText(), want) || len(p.Changes) != 0 {
			t.Errorf("want a refusal with %q: %+v", want, p)
		}
	}
}

// changedLines are the lines of the new text that the old text lacks.
func changedLines(old string, p *Plan) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimSuffix(p.Text(), "\n"), "\n") {
		if !strings.Contains(old, l+"\n") {
			out = append(out, l)
		}
	}
	return out
}

func TestAssignBringsTheTermWithItsDescendantsAndChangesOnlyTheCollectionLine(t *testing.T) {
	reg := zooRegister(t, zoo)
	for _, c := range []struct {
		collection, member string
		terms              []string
	}{
		{"Empty", "Animal", []string{"zoo.trm.animal", "zoo.trm.dog", "zoo.trm.puppy"}},
		{"Land", "Animal", []string{"zoo.trm.animal"}}, // Dog and Puppy were in already
		{"Land", "Fish", []string{"zoo.trm.fish"}},
		{"Empty", "Wild", []string{"zoo.trm.animal", "zoo.trm.dog", "zoo.trm.puppy", "zoo.trm.fish"}}, // a collection as member
	} {
		p := (&Set{Own: reg}).PlanAssign(c.collection, c.member, nil)
		if p.Refused() || !slices.Equal(p.Terms, c.terms) {
			t.Errorf("assign %s %s: terms %v (refusals %v), want %v", c.collection, c.member, p.Terms, p.Refusals, c.terms)
		}
		if got := changedLines(zoo, p); len(got) != 1 || !strings.Contains(got[0], `"kind": "collection", "name": "`+c.collection+`"`) {
			t.Errorf("assign %s %s: only the collection line changes: %v", c.collection, c.member, got)
		}
	}
	p := (&Set{Own: reg}).PlanAssign("Empty", "Animal", nil)
	if !strings.Contains(p.Text(), `"members": ["0001"], "form": "list"}`) {
		t.Errorf("only the term itself is stored, the descendants come by inheritance:\n%s", p.Text())
	}
}

func TestAssignRefusals(t *testing.T) {
	reg := zooRegister(t, zoo)
	for _, c := range []struct{ collection, member, want string }{
		{"Wild", "Fish", "is already a member"},
		{"Land", "Wild", "a cycle"}, // Wild holds Land
		{"Land", "Land", "a cycle"},
		{"Dog", "Fish", "is a term, not a collection"},
		{"Land", "nobody", "no term, term reference, collection or collection reference"},
	} {
		if p := (&Set{Own: reg}).PlanAssign(c.collection, c.member, nil); !p.Refused() || !strings.Contains(p.RefusalText(), c.want) || len(p.Changes) != 0 {
			t.Errorf("assign %s %s: want a refusal with %q: %+v", c.collection, c.member, c.want, p.Refusals)
		}
	}
}

func TestAssignOfAnAlreadyInheritedTermIsAcceptedAndBringsNothing(t *testing.T) {
	reg := zooRegister(t, zoo)
	p := (&Set{Own: reg}).PlanAssign("Land", "Puppy", nil) // Land holds Dog, so Puppy is in
	if p.Refused() || len(p.Changes) != 1 || !strings.Contains(p.Text(), `"members": ["0002", "0003"]`) {
		t.Fatalf("plan %+v\n%s", p, p.Text())
	}
	if terms, ok := p.Obj().Get("terms"); !ok || len(terms.([]string)) != 0 {
		t.Errorf("the plan JSON has an empty terms list: %v %v", terms, ok)
	}
	if _, ok := solo(reg).PlanAdd(NewTerm{Name: "X", Summary: "S."}, nil).Obj().Get("terms"); ok {
		t.Error("a plan of add has no terms")
	}
}

func TestUnassignTakesOutADirectMemberAndKeepsWhatAnotherMemberBrings(t *testing.T) {
	reg := zooRegister(t, zoo)
	p := (&Set{Own: reg}).PlanUnassign("Wild", "Animal", nil)
	// Dog and Puppy stay: Wild still holds Land, which holds Dog
	if p.Refused() || !slices.Equal(p.Terms, []string{"zoo.trm.animal"}) || !strings.Contains(p.Text(), `"members": ["00a1", "0004"]`) {
		t.Errorf("unassign Animal: %+v\n%s", p, p.Text())
	}
	if p := (&Set{Own: reg}).PlanUnassign("Land", "Dog", nil); p.Refused() || !strings.Contains(p.Text(), `"members": [], "form": "table"`) ||
		!slices.Equal(p.Terms, []string{"zoo.trm.dog", "zoo.trm.puppy"}) {
		t.Errorf("the last member leaves an empty list, not a missing key: %+v\n%s", p.Terms, p.Text())
	}
	if p := (&Set{Own: reg}).PlanUnassign("Wild", "Puppy", nil); !p.Refused() || !strings.Contains(p.RefusalText(), "no direct member") {
		t.Errorf("a term that is only inherited is no direct member: %+v", p.Refusals)
	}
}
