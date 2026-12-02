package glossarycmd

import (
	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
)

func addVerb() cli.Verb {
	list := func(flag, metavar, help string) cli.Arg {
		return cli.Arg{Flags: []string{flag}, Action: cli.Append, Metavar: []string{metavar}, Help: help}
	}
	return cli.Verb{
		Name: "add", Help: "add a term to the own register",
		Description: "add a term with a generated ID to the own register: status draft, handle " +
			"<scope>.trm.<slug>, one new line in the register file, kept sorted by ID. A name, alias " +
			"or avoid entry that another term of the register holds (case-blind, by slug) is refused " +
			"and names that term. --dry-run prints the plan and writes nothing; --json prints the plan, " +
			"refusals included.",
		Args: []cli.Arg{
			{Flags: []string{"--name"}, Required: true, Metavar: []string{"NAME"}, Help: "the term's name"},
			{Flags: []string{"--summary"}, Required: true, Metavar: []string{"TEXT"}, Help: "short definition, at most three sentences"},
			{Flags: []string{"--description"}, Metavar: []string{"TEXT"}, Help: "longer explanation"},
			list("--alias", "NAME[@LANG]", "another name, with its language after @ (repeatable)"),
			list("--avoid", "WORD", "a discouraged name that finds this term (repeatable)"),
			list("--parent", "TERM", "name, alias, handle or ID of the parent term (repeatable)"),
			list("--ref", "TYPE=TARGET", "typed reference: documentation, architecture or code (repeatable)"),
			{Flags: []string{"--status"}, Metavar: []string{"STATUS"}, Help: "draft (default) or approved"},
			{Flags: []string{"--language-neutral"}, Action: cli.StoreTrue, Help: "the name is valid in all languages"},
			dryRunFlag(), cli.JSON(),
		},
	}
}

// runAdd is `glossary add`: the core plans, answer applies and prints.
func runAdd(root string, a *cli.Args) (any, error) {
	reg, err := glossary.Open(root)
	if err != nil {
		return nil, err
	}
	for _, note := range reg.Notes {
		envelope.Note(note)
	}
	return answer(root, reg.PlanAdd(glossary.NewTerm{
		Name: a.String("name"), Summary: a.String("summary"), Description: a.String("description"),
		Status: a.String("status"), Aliases: a.Strings("alias"), Avoid: a.Strings("avoid"),
		Parents: a.Strings("parent"), References: a.Strings("ref"), LanguageNeutral: a.Bool("language_neutral"),
	}, dependentCheck), a)
}
