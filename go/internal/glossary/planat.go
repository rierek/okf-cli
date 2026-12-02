package glossary

// PlanRenameAt is the rename plan of the verb `okf glossary rename` and of the TUI dialog: the
// registers are read from disk (OpenAll), the plan carries the dependent check. notes are the
// warnings of reading the registers, also when planning then fails. Both adapters call it, so
// they cannot open the registers differently.
func PlanRenameAt(root, query, name string) (plan *RenamePlan, notes []string, err error) {
	set, err := OpenAll(root)
	if err != nil {
		return nil, nil, err
	}
	notes = append(notes, set.Own.Notes...)
	notes = append(notes, set.Notes...)
	plan, err = set.PlanRename(root, query, name, NewDependentCheck(root))
	return plan, notes, err
}

// PlanRemoveAt is the remove plan of the verb `okf glossary remove` and of the TUI dialog: the
// host is opened (OpenHost), which is where the impact of the removal is decided. The notes are
// in plan.Report.
func PlanRemoveAt(root, query string) (*RemovePlan, error) {
	set, err := OpenHost(root)
	if err != nil {
		return nil, err
	}
	return set.PlanRemove(root, query)
}
