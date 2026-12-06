package glossary

import "fmt"

// stale is the check of the pointers to other registers (R27): one warning for each pointer whose
// handle no longer matches the entry its ID finds there (the origin renamed it; `update` heals
// it). A register the host does not give is a note, never an error: its pointers cannot be checked.
func (d *dataCheck) stale() {
	set, err := d.others()
	if err != nil {
		return
	}
	stale, unavailable := set.StaleHandles()
	for _, n := range set.SkipNotes(unavailable) {
		d.env.Note(n)
	}
	for _, s := range stale {
		d.report(SeverityWarning, s.Record, fmt.Sprintf("has the field %s pointing to another register by the handle %s, but that entry is now called %s", s.Field, s.From, s.To), "run okf glossary update to correct the handle")
	}
}
