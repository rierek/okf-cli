package glossary

import (
	"fmt"
	"strings"
)

// crossHierarchy reports every group of terms that hold each other up through more than one
// register of the registers available to the root (R42): the own one, the included ones, or at a
// KC root the published ones. A cycle in the data never blocks a write; it is reported as long as
// it exists. The own register is the one the check read already. A register that could not be
// read, or entered by a term reference, is named in the notes of the report; when the set cannot
// be opened at all the own findings stand and one note says why.
func (d *dataCheck) crossHierarchy() {
	set, err := OpenAllWith(d.env.Root, d.env.Config, d.reg)
	if err != nil {
		d.env.Note("hierarchy across registers not checked: " + err.Error())
		return
	}
	for _, note := range set.Notes {
		d.env.Note(note)
	}
	groups, unchecked := set.hierarchyCycles()
	for _, group := range groups {
		path := set.cyclePath(group)
		names := make([]string, len(path))
		for i, n := range path {
			names[i] = n.label()
		}
		message := "hierarchy cycle across registers: " + strings.Join(names, " -> ")
		if len(group) > len(path)-1 {
			held := make([]string, len(group))
			for i, n := range group {
				held[i] = n.label()
			}
			message += fmt.Sprintf(" (the group holds %d terms: %s)", len(group), strings.Join(held, ", "))
		}
		d.findings = append(d.findings, Finding{Severity: SeverityError, Subject: group[0].label(), Message: message})
	}
	for _, scope := range unchecked {
		d.env.Note(uncheckedNote(scope))
	}
}
