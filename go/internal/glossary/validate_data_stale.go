package glossary

// stale is the check of the pointers to other registers (R27): one warning for each pointer whose
// handle no longer matches the entry its ID finds there (the origin renamed it; `update` heals
// it). A register the host does not give is a note, never an error: its pointers cannot be checked.
func (d *dataCheck) stale() {
	set, err := d.others()
	if err != nil {
		d.env.Note("stale handles not checked: " + err.Error())
		return
	}
	stale, unavailable := set.StaleHandles()
	for _, n := range set.SkipNotes(unavailable) {
		d.env.Note(n)
	}
	for _, s := range stale {
		d.report(SeverityWarning, s.Record, "%s: stale handle %s, the entry is now %s (okf glossary update heals it)", s.Field, s.From, s.To)
	}
}
