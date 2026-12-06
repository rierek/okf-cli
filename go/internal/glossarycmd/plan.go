package glossarycmd

import (
	"fmt"
	"strings"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/glossary"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

// dryRunFlag is the `--dry-run` option of every write verb.
func dryRunFlag() cli.Arg {
	return cli.Arg{Flags: []string{"--dry-run"}, Action: cli.StoreTrue, Help: "print the plan and leave the register file unchanged"}
}

// answer ends a write verb: settle applies the plan, then the plan is printed. The data of --json
// is the plan, as the TUI shows it.
func answer(root string, plan *glossary.Plan, a *cli.Args) (any, error) {
	data, err := settle(root, plan, a)
	if err != nil {
		return nil, err
	}
	if a.JSON {
		nextStep(a, len(plan.Changes) > 0)
		return data, nil
	}
	stdio.Print(planText(plan, a))
	nextStep(a, len(plan.Changes) > 0)
	return nil, nil
}

// nextStep is the Next line of a write verb that changed or would change something: a preview ends
// with the same command without --dry-run, a write with the check of the register. Where nothing
// changed there is no next step.
func nextStep(a *cli.Args, changed bool) {
	switch {
	case !changed:
	case a.Bool("dry_run"):
		envelope.Next(a.Rerun("", "--dry-run"))
	default:
		envelope.Next("okf glossary validate")
	}
}

// tally is one count of a summary line, worded by its past participle: "2 added" or, for a change
// in a preview, "2 would be added". A count that is no change (skipped, unchanged) reads the same
// in both.
type tally struct {
	n       int
	done    string
	planned bool
}

// summaryLine is `<verb>: <counts>`, the closing line of a write verb. In a preview the counts say
// `would`; nothing counted reads `0 changes`.
func summaryLine(a *cli.Args, tallies ...tally) string {
	dry, paint := a.Bool("dry_run"), textout.Stdout()
	var parts []string
	for _, t := range tallies {
		switch {
		case t.n == 0:
		case dry && t.planned:
			parts = append(parts, fmt.Sprintf("%d %s be %s", t.n, paint("would"), t.done))
		default:
			parts = append(parts, fmt.Sprintf("%d %s", t.n, t.done))
		}
	}
	if len(parts) == 0 {
		parts = []string{"0 changes"}
	}
	return a.Path[len(a.Path)-1] + ": " + strings.Join(parts, ", ") + "\n"
}

// writePlan is what settle needs of a plan: the register plan of the core, or a plan that writes
// more files with it (rename).
type writePlan interface {
	Apply(root string) error
	Refused() bool
	RefusalText() string
	Warnings() []string
	Obj() pyjson.Obj
}

// settle is the part of a write verb that every answer shares: the core has planned; unless the
// plan is refused or the run is dry the plan is applied. A refused plan exits invalid_input with
// the refusals as message and, in --json, the plan as data. Findings of the dependent check that
// do not block go out through the call-note path. It returns the plan as data.
func settle(root string, plan writePlan, a *cli.Args) (pyjson.Obj, error) {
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
	for _, w := range plan.Warnings() {
		envelope.Note(w)
	}
	return data, nil
}

// planText is the text answer of a plan: a line per change, for a dry run the diff of the file, and
// the summary.
func planText(plan *glossary.Plan, a *cli.Args) string {
	dry, paint := a.Bool("dry_run"), textout.Stdout()
	var sb strings.Builder
	var added, changed, removed int
	for _, c := range plan.Changes {
		fmt.Fprintln(&sb, changeText(c, dry, paint))
		switch c.Op {
		case glossary.OpAdd:
			added++
		case glossary.OpReplace:
			changed++
		case glossary.OpRemove:
			removed++
		}
	}
	word := map[string]string{"assign": "joins", "unassign": "leaves", "reference": "brings"}[plan.Verb]
	if plan.Verb == "reference" && len(plan.Terms) > 0 {
		fmt.Fprintf(&sb, "  the reference brings %s\n", textout.Plural(len(plan.Terms), "term", "terms"))
	}
	for _, term := range plan.Terms {
		fmt.Fprintf(&sb, "  %s: %s\n", word, term)
	}
	if plan.Terms != nil && len(plan.Terms) == 0 && len(plan.Changes) > 0 {
		fmt.Fprintf(&sb, "  no term %s\n", word)
	}
	if dry {
		sb.WriteString(plan.Diff())
	}
	if len(plan.Changes) == 0 {
		sb.WriteString(strings.TrimSuffix(summaryLine(a), "\n") + ", the register already holds these values\n")
		return sb.String()
	}
	sb.WriteString(summaryLine(a, tally{added, "added", true}, tally{changed, "changed", true}, tally{removed, "removed", true}))
	return sb.String()
}

func changeText(c glossary.Change, dry bool, paint textout.Painter) string {
	verb := map[string][2]string{
		glossary.OpAdd:     {"added", "add"},
		glossary.OpReplace: {"changed", "change"},
		glossary.OpRemove:  {"removed", "remove"},
	}[c.Op]
	text := verb[0]
	if dry {
		text = paint("would") + " " + verb[1]
	}
	if c.Entry == nil {
		return text + " " + c.ID
	}
	if c.Entry.Kind == glossary.KindTermRef {
		return fmt.Sprintf("%s %s  %s  %s", text, c.ID, c.Entry.Kind, c.Entry.Target)
	}
	text += fmt.Sprintf(" %s#%s  %s", c.Entry.Handle, c.ID, c.Entry.Kind)
	if c.Entry.Status != "" {
		text += "  " + c.Entry.Status
	}
	return text
}
