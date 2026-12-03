package glossarycmd

import (
	"slices"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

func addVerb() cli.Verb {
	list := func(flag, metavar, help string) cli.Arg {
		return cli.Arg{Flags: []string{flag}, Action: cli.Append, Metavar: []string{metavar}, Help: help}
	}
	return cli.Verb{
		Name: "add", Help: "add a term or, with --collection, a collection to the own register",
		Description: "add a term with a generated ID to the own register: status draft, handle " +
			"<scope>.trm.<slug>, one new line in the register file, kept sorted by ID. A name, alias " +
			"or avoid entry that another term of the register holds (case-blind, by slug) is refused " +
			"and names that term. With --collection the entry is a collection with handle " +
			"<scope>.col.<slug>: --member, --form and --names-lang apply to it; --alias, --avoid, " +
			"--parent, --ref, --status and --language-neutral apply to a term. --dry-run prints the " +
			"plan and writes nothing; --json prints the plan, refusals included.",
		Args: []cli.Arg{
			{Flags: []string{"--name"}, Required: true, Metavar: []string{"NAME"}, Help: "the term's name"},
			{Flags: []string{"--summary"}, Required: true, Metavar: []string{"TEXT"}, Help: "short definition, at most three sentences"},
			{Flags: []string{"--description"}, Metavar: []string{"TEXT"}, Help: "longer explanation"},
			list("--alias", "NAME[@LANG]", "another name, with its language after @ (repeatable)"),
			list("--avoid", "WORD", "a discouraged name that finds this term (repeatable)"),
			list("--parent", "TERM", "name, alias, handle or ID of the parent term, or the handle of a foreign term the register references directly (repeatable)"),
			list("--ref", "TYPE=TARGET", "typed reference: documentation, architecture, code or a type of the register's schema extension (repeatable)"),
			{Flags: []string{"--status"}, Metavar: []string{"STATUS"}, Help: "draft (default) or approved"},
			{Flags: []string{"--language-neutral"}, Action: cli.StoreTrue, Help: "the name is valid in all languages"},
			{Flags: []string{"--collection"}, Action: cli.StoreTrue, Help: "add a collection instead of a term"},
			list("--member", "ENTRY", "collection: name, alias, handle or ID of a member term or collection (repeatable)"),
			{Flags: []string{"--form"}, Metavar: []string{"FORM"}, Help: "collection: list (default) or table"},
			{Flags: []string{"--names-lang"}, Metavar: []string{"LANG"}, Help: "collection: show names in this language"},
			dryRunFlag(), cli.JSON(),
		},
	}
}

// runAdd is `glossary add`: the core plans, answer applies and prints.
func runAdd(root string, a *cli.Args) (any, error) {
	collection := a.Bool("collection")
	for _, o := range []struct {
		flag        string
		set, ofTerm bool
	}{
		{"--alias", len(a.Strings("alias")) > 0, true}, {"--avoid", len(a.Strings("avoid")) > 0, true},
		{"--parent", len(a.Strings("parent")) > 0, true}, {"--ref", len(a.Strings("ref")) > 0, true},
		{"--status", a.String("status") != "", true}, {"--language-neutral", a.Bool("language_neutral"), true},
		{"--member", len(a.Strings("member")) > 0, false}, {"--form", a.String("form") != "", false},
		{"--names-lang", a.String("names_lang") != "", false},
	} {
		if o.set && o.ofTerm == collection {
			what := map[bool]string{true: "a collection", false: "a term"}[collection]
			return nil, okferr.Newf(okferr.InvalidInput, "%s does not apply to %s", o.flag, what)
		}
	}
	set, err := glossary.OpenAll(root)
	if err != nil {
		return nil, err
	}
	for _, note := range slices.Concat(set.Own.Notes, set.Notes) {
		envelope.Note(note)
	}
	if collection {
		return answer(root, set.PlanAddCollection(glossary.NewCollection{
			Name: a.String("name"), Summary: a.String("summary"), Description: a.String("description"),
			Form: a.String("form"), NamesLang: a.String("names_lang"), Members: a.Strings("member"),
		}, glossary.NewDependentCheck(root)), a)
	}
	return answer(root, set.PlanAdd(glossary.NewTerm{
		Name: a.String("name"), Summary: a.String("summary"), Description: a.String("description"),
		Status: a.String("status"), Aliases: a.Strings("alias"), Avoid: a.Strings("avoid"),
		Parents: a.Strings("parent"), References: a.Strings("ref"), LanguageNeutral: a.Bool("language_neutral"),
	}, glossary.NewDependentCheck(root)), a)
}
