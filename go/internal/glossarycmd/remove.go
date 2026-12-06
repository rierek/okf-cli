package glossarycmd

import (
	"strings"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/glossary"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func removeVerb() cli.Verb {
	return cli.Verb{
		Name: "remove", Help: "remove a term, collection or reference of the own register and leave a tombstone",
		Description: "remove one term, collection, term reference or collection reference of the own register: its " +
			"line becomes the tombstone `{id, kind: \"removed\"}`, which stays for good (no verb purges it) so that " +
			"the ID is never given out again; `show` reports the ID as removed. The verb refuses, exits 2 and names " +
			"every place while `impact` lists a use on the host: own children, collection memberships (a leaf under " +
			"a member term too), document blocks, enumeration values, enumeration fields of a schema extension that " +
			"draw from the entry, and references and their children in other registers. A term that another register reaches only through a `subtree` reference blocks only when that " +
			"register uses it. Removing an own reference refuses while something in the own root runs through it. " +
			"Registers that are not on the host and documents of other roots are named as not checked and never " +
			"block; there is no force flag. Nothing else is rewritten: move the uses first (`set`, `assign`, " +
			"`unassign`) and enter the old name into the successor's `avoid` after the removal. A TARGET that names " +
			"entries in several registers is refused and lists every hit. --dry-run prints the plan and the diff and " +
			"writes nothing; --json prints the plan with the impact report.",
		Args: []cli.Arg{
			{Dest: "target", Metavar: []string{"TARGET"}, Help: "handle, `handle#id`, name or ID of the entry; `scope#id` of a reference"},
			dryRunFlag(), cli.JSON(),
		},
	}
}

// runRemove is `glossary remove`: the core opens the host, asks the impact core and plans the
// tombstone; this applies the plan unless the run is dry and prints it.
func runRemove(root string, a *cli.Args) (any, error) {
	plan, err := glossary.PlanRemoveAt(root, a.String("target"))
	if err != nil {
		return nil, err
	}
	if plan.Report != nil {
		for _, note := range plan.Report.Notes {
			envelope.Note(note)
		}
	}
	data, err := settle(root, plan, a)
	if err != nil {
		return nil, err
	}
	if a.JSON {
		nextStep(a, true)
		return data, nil
	}
	stdio.Print(removeText(plan, a))
	nextStep(a, true)
	return nil, nil
}

// removeText is the text answer: the tombstone, what was not checked, for a dry run the diff, and
// the summary.
func removeText(plan *glossary.RemovePlan, a *cli.Args) string {
	var sb strings.Builder
	verb := "removed"
	if a.Bool("dry_run") {
		verb = textout.Stdout()("would") + " remove"
	}
	sb.WriteString(verb + " " + plan.Target() + ": the register keeps the tombstone " + plan.Changes[0].Entry.JSON() + "\n")
	if len(plan.Report.NotChecked) > 0 {
		sb.WriteString("not checked: " + strings.Join(plan.Report.NotChecked, "; ") + "\n")
	}
	if a.Bool("dry_run") {
		sb.WriteString(plan.Diff())
	}
	sb.WriteString(summaryLine(a, tally{1, "removed", "remove"}))
	return sb.String()
}
