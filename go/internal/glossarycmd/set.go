package glossarycmd

import (
	"slices"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
)

func setVerb() cli.Verb {
	return cli.Verb{
		Name: "set", Help: "change fields of a term of the own register",
		Description: "change the fields of one term, all in one write. A list field (aliases, avoid, " +
			"references, parents) is replaced as a whole; an empty value empties a list or the description, " +
			"an empty summary is refused. An enumeration field of the schema extension takes the handle#id of a " +
			"term below its origin term. handle, kind, " +
			"id and name are refused, status takes only approved, and a word that another term holds " +
			"or a parent that makes a cycle is refused. --dry-run prints the plan and writes nothing; " +
			"--json prints the plan, refusals included.",
		Args: []cli.Arg{
			{Dest: "term", Metavar: []string{"TERM"}, Help: "name, alias, handle or ID of the term"},
			{Dest: "assignments", Nargs: cli.OneOrMore, Metavar: []string{"FIELD=VALUE"}, Help: "the new value of a field"},
			dryRunFlag(), cli.JSON(),
		},
	}
}

// runSet is `glossary set`: the core plans, answer applies and prints.
func runSet(root string, a *cli.Args) (any, error) {
	set, err := glossary.OpenAll(root)
	if err != nil {
		return nil, err
	}
	for _, note := range slices.Concat(set.Own.Notes, set.Notes) {
		envelope.Note(note)
	}
	return answer(root, set.PlanSet(a.String("term"), a.Strings("assignments"), glossary.NewDependentCheck(root)), a)
}
