package glossary

import "strings"

// crossHierarchy reports every hierarchy cycle that runs through more than one register of the
// registers available to the root (R42): the own one, the included ones, or at a KC root the
// published ones. A cycle in the data never blocks a write; it is reported as long as it exists.
// The registers the check could not read, or could not follow a term reference into, are named in
// the notes of the report.
func (d *dataCheck) crossHierarchy() error {
	set, err := OpenAll(d.env.Root)
	if err != nil {
		return err
	}
	for _, note := range set.Notes {
		d.env.Note(note)
	}
	cycles, unchecked := set.hierarchyCycles()
	for _, cycle := range cycles {
		names := make([]string, 0, len(cycle)+1)
		for _, n := range append(cycle, cycle[0]) {
			names = append(names, n.label())
		}
		d.findings = append(d.findings, Finding{Severity: SeverityError, Subject: cycle[0].label(),
			Message: "hierarchy cycle across registers: " + strings.Join(names, " -> ")})
	}
	for _, scope := range unchecked {
		d.env.Note(uncheckedNote(scope))
	}
	return nil
}
