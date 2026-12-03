package glossarycmd

import (
	"slices"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
)

func assignVerb() cli.Verb {
	return membershipVerb("assign", "put a term or collection into a collection",
		"make TERM a member of COLLECTION: the term and all its descendants are in the collection "+
			"(inherited membership has no exceptions; to get fewer terms assign the wanted children one by one). "+
			"TERM may be a collection: nested collections are resolved, a term reached twice counts once, "+
			"and the outermost collection sets the presentation. A collection that already holds the "+
			"other is refused (cycle). --dry-run lists the terms that come along and writes nothing; "+
			"--json prints the plan.")
}

func unassignVerb() cli.Verb {
	return membershipVerb("unassign", "take a term or collection out of a collection",
		"remove the assignment of TERM to COLLECTION. Only a direct member can be taken out; a term "+
			"that another member of the collection still brings stays in it. --dry-run lists the terms "+
			"that leave and writes nothing; --json prints the plan.")
}

func membershipVerb(name, help, description string) cli.Verb {
	return cli.Verb{
		Name: name, Help: help, Description: description,
		Args: []cli.Arg{
			{Dest: "collection", Metavar: []string{"COLLECTION"}, Help: "name, alias, handle or ID of the collection"},
			{Dest: "term", Metavar: []string{"TERM"}, Help: "name, alias, handle or ID of the term or collection"},
			dryRunFlag(), cli.JSON(),
		},
	}
}

// runAssign is `glossary assign`: the core plans, answer applies and prints.
func runAssign(root string, a *cli.Args) (any, error) {
	return runMembership(root, a, (*glossary.Set).PlanAssign)
}

// runUnassign is `glossary unassign`.
func runUnassign(root string, a *cli.Args) (any, error) {
	return runMembership(root, a, (*glossary.Set).PlanUnassign)
}

func runMembership(root string, a *cli.Args, plan func(*glossary.Set, string, string, glossary.DependentCheck) *glossary.Plan) (any, error) {
	set, err := glossary.OpenAll(root)
	if err != nil {
		return nil, err
	}
	for _, note := range slices.Concat(set.Own.Notes, set.Notes) {
		envelope.Note(note)
	}
	return answer(root, plan(set, a.String("collection"), a.String("term"), glossary.NewDependentCheck(root)), a)
}
