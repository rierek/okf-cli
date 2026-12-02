package glossarycmd

import (
	"fmt"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// dependentCheck is the check every write verb hands to the core's plan step. It stays nil until
// the impact work (OKFT-5xb2, OKFT-q4y5) fills it.
var dependentCheck glossary.DependentCheck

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
		return data, nil
	}
	stdio.Print(planText(plan, a.Bool("dry_run")))
	return nil, nil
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

// planText is the text answer of a plan: a line per change, and for a dry run the diff of the file.
func planText(plan *glossary.Plan, dry bool) string {
	var sb strings.Builder
	for _, c := range plan.Changes {
		fmt.Fprintln(&sb, changeText(c, dry))
	}
	if len(plan.Changes) == 0 {
		sb.WriteString("no change: the register already holds these values\n")
	}
	word := map[string]string{"assign": "joins", "unassign": "leaves", "reference": "brings"}[plan.Verb]
	if plan.Verb == "reference" && len(plan.Terms) > 0 {
		fmt.Fprintf(&sb, "  the reference brings %d %s\n", len(plan.Terms), map[bool]string{true: "term", false: "terms"}[len(plan.Terms) == 1])
	}
	for _, term := range plan.Terms {
		fmt.Fprintf(&sb, "  %s: %s\n", word, term)
	}
	if plan.Terms != nil && len(plan.Terms) == 0 && len(plan.Changes) > 0 {
		fmt.Fprintf(&sb, "  no term %s\n", word)
	}
	if dry {
		sb.WriteString("dry run: the register file stays unchanged\n")
		sb.WriteString(plan.Diff())
	}
	return sb.String()
}

func changeText(c glossary.Change, dry bool) string {
	verb := map[string][2]string{
		glossary.OpAdd:     {"added", "would add"},
		glossary.OpReplace: {"changed", "would change"},
		glossary.OpRemove:  {"removed", "would remove"},
	}[c.Op]
	text := verb[0]
	if dry {
		text = verb[1]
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
