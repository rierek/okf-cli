package glossarycmd

import (
	"slices"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
)

func referenceVerb() cli.Verb {
	return cli.Verb{
		Name: "reference", Help: "use a term or collection of another register without copying it",
		Description: "add a term reference to the own register: an entry with its own ID that points at TARGET, " +
			"with a reach, and holds no content of its own. TARGET is the handle, `handle#id`, name, alias or ID " +
			"of a term of an available register; an ID or name that several registers hold is refused and every " +
			"hit is listed. A target that the register already references stays one entry, exit 0; --reach " +
			"changes the reach of that entry. Reach term (default for a new entry) brings the term and the " +
			"referenced children below it in an unbroken chain; reach subtree brings the term and every " +
			"descendant in the current state of the origin. The answer counts the terms the reference " +
			"brings. A foreign draft cannot be referenced. A collection of another register gets a " +
			"collection reference instead: an own entry with its own ID and its own name, so its handle is " +
			"`<scope>.col.<slug of the name>`; --name chooses the name (default: the name of the collection), " +
			"which stays fixed afterwards (names compare by slug). --dry-run prints the plan and writes " +
			"nothing; --json prints the plan, refusals included.",
		Args: []cli.Arg{
			{Dest: "target", Metavar: []string{"TARGET"}, Help: "handle, `handle#id`, name, alias or ID of the foreign term or collection"},
			{Flags: []string{"--name"}, Metavar: []string{"NAME"}, Help: "collection reference: its name, and so its handle (default: the name of the collection)"},
			{Flags: []string{"--reach"}, Choices: []string{"term", "subtree"}, Metavar: []string{"REACH"},
				Help: "term (default for a new entry) or subtree; without it an existing entry keeps its reach; not valid for a collection"},
			dryRunFlag(), cli.JSON(),
		},
	}
}

// runReference is `glossary reference`: the core plans, answer applies and prints.
func runReference(root string, a *cli.Args) (any, error) {
	set, err := glossary.OpenAll(root)
	if err != nil {
		return nil, err
	}
	for _, note := range slices.Concat(set.Own.Notes, set.Notes) {
		envelope.Note(note)
	}
	return answer(root, set.PlanReference(a.String("target"), a.String("name"), a.String("reach"), glossary.NewDependentCheck(root)), a)
}
