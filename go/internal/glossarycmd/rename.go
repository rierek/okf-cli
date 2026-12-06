package glossarycmd

import (
	"fmt"
	"strings"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/glossary"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func renameVerb() cli.Verb {
	return cli.Verb{
		Name: "rename", Help: "give a term or collection of the own register a new name and handle",
		Description: "change the name of one term or collection and, from the new slug, its handle; the ID " +
			"stays. Every `handle#id` that points to it in a pointer field of the schema extension, in " +
			"the extension file and in a block marker of a Markdown document of the own root gets the new " +
			"handle. No alias or avoid entry keeps the old name. A name that another term holds as name, " +
			"alias or avoid entry, that the term itself holds as alias or avoid entry, or that gives the " +
			"slug of another collection, is refused and names that entry; so is a TERM that names entries in " +
			"several registers (every hit is listed); a refused run writes nothing. Stale handles of pointers " +
			"to other registers in the own register become the current ones. --dry-run prints the plan and the diffs and writes " +
			"nothing; --json prints the plan with the ID, the old and the new handle.",
		Args: []cli.Arg{
			{Dest: "term", Metavar: []string{"TERM"}, Help: "name, alias, handle or ID of the term or collection"},
			{Dest: "name", Metavar: []string{"NEW_NAME"}, Help: "the new name"},
			dryRunFlag(), cli.JSON(),
		},
	}
}

// runRename is `glossary rename`: the core plans the register, the extension and the documents,
// this applies the plan unless the run is dry and prints it.
func runRename(root string, a *cli.Args) (any, error) {
	plan, notes, err := glossary.PlanRenameAt(root, a.String("term"), a.String("name"))
	for _, note := range notes {
		envelope.Note(note)
	}
	if err != nil {
		return nil, err
	}
	data, err := settle(root, plan, a)
	if err != nil {
		return nil, err
	}
	if a.JSON {
		nextStep(a, true)
		return data, nil
	}
	stdio.Print(renameText(plan, a))
	nextStep(a, true)
	return nil, nil
}

// renameText is the text answer: the rename, a line per other record whose pointers change and per
// file that is rewritten, for a dry run the diffs, and the summary.
func renameText(plan *glossary.RenamePlan, a *cli.Args) string {
	dry, paint := a.Bool("dry_run"), textout.Stdout()
	rename, rewrite := "renamed", "rewrote"
	if dry {
		rename, rewrite = paint("would")+" rename", paint("would")+" rewrite"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s to %s#%s\n", rename, plan.OldHandle, plan.NewHandle, plan.ID)
	rewrites := len(plan.Files)
	for _, c := range plan.Changes {
		if c.ID != plan.ID {
			fmt.Fprintf(&sb, "  %s the pointers of %s\n", rewrite, c.ID)
			rewrites++
		}
	}
	for _, e := range plan.Files {
		fmt.Fprintf(&sb, "  %s %s\n", rewrite, e.Path)
	}
	if dry {
		sb.WriteString(plan.Diff())
	}
	sb.WriteString(summaryLine(a, tally{1, "renamed", "rename"}, tally{rewrites, "rewrote", "rewrite"}))
	return sb.String()
}
