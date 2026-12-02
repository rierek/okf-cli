package glossarycmd

import (
	"fmt"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

func renameVerb() cli.Verb {
	return cli.Verb{
		Name: "rename", Help: "give a term or collection of the own register a new name and handle",
		Description: "change the name of one term or collection and, from the new slug, its handle; the ID " +
			"stays. Every `handle#id` that points to it in a pointer field of the schema extension, in " +
			"the extension file and in a block marker of a Markdown document of the own root gets the new " +
			"handle. No alias or avoid entry keeps the old name. A name that another term holds as name, " +
			"alias or avoid entry, or that gives the slug of another collection, is refused and names that " +
			"entry; a refused run writes nothing. --dry-run prints the plan and the diffs and writes " +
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
	reg, err := glossary.Open(root)
	if err != nil {
		return nil, err
	}
	for _, note := range reg.Notes {
		envelope.Note(note)
	}
	plan, err := reg.PlanRename(root, a.String("term"), a.String("name"), dependentCheck)
	if err != nil {
		return nil, err
	}
	dry := a.Bool("dry_run")
	if !plan.Refused() && !dry {
		if err := plan.Apply(root); err != nil {
			return nil, err
		}
	}
	data := plan.Obj()
	if plan.Refused() {
		return nil, okferr.WithResult(okferr.InvalidInput, plan.RefusalText(), data)
	}
	for _, f := range plan.Findings {
		envelope.Note(f.Message)
	}
	if a.JSON {
		return data, nil
	}
	stdio.Print(renameText(plan, dry))
	return nil, nil
}

// renameText is the text answer: the rename, a line per other record whose pointers change and per
// file that is rewritten, and for a dry run the diffs.
func renameText(plan *glossary.RenamePlan, dry bool) string {
	rename, rewrite := "renamed", "rewrote"
	if dry {
		rename, rewrite = "would rename", "would rewrite"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s to %s#%s\n", rename, plan.OldHandle, plan.NewHandle, plan.ID)
	for _, c := range plan.Changes {
		if c.ID != plan.ID {
			fmt.Fprintf(&sb, "  %s the pointers of %s\n", rewrite, c.ID)
		}
	}
	for _, e := range plan.Files {
		fmt.Fprintf(&sb, "  %s %s\n", rewrite, e.Path)
	}
	if dry {
		sb.WriteString("dry run: nothing is written\n")
		sb.WriteString(plan.Diff())
	}
	return sb.String()
}
