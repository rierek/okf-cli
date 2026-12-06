package glossary

// PlanRenameAt plans the rename of the term or collection that query names, to name. It reads the
// registers of root from disk (OpenAll) and plans with the dependent check (NewDependentCheck), so
// the plan carries what the rename does in other registers. notes are the warnings of reading the
// registers, returned also when planning then fails.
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

// PlanRemoveAt plans the removal of the entry that query names. It opens the host of root
// (OpenHost), the registers over which the impact of the removal is decided; the plan refuses
// when the entry is in use. The notes of reading are in plan.Report.
func PlanRemoveAt(root, query string) (*RemovePlan, error) {
	set, err := OpenHost(root)
	if err != nil {
		return nil, err
	}
	return set.PlanRemove(root, query)
}
