package glossary

import "testing"

// Two registers that point their term references at each other must end the walk, not loop.
func TestTermOriginEndsOnALoopOfReferences(t *testing.T) {
	read := func(scope, data string) *Register {
		reg, err := Read(scope, []byte(data))
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	own := read("a", `{"id": "0a01", "kind": "termref", "target": "b#1111", "reach": "term"}`+"\n")
	b := read("b", `{"id": "1111", "kind": "termref", "target": "c#2222", "reach": "term"}`+"\n")
	c := read("c", `{"id": "2222", "kind": "termref", "target": "b#1111", "reach": "term"}`+"\n")
	set := &Set{Own: own, Others: []*Register{b, c}}
	if rec, _, _ := set.termOrigin(&own.Records[0]); rec != nil {
		t.Errorf("a loop has no origin, got %v", rec)
	}
}
