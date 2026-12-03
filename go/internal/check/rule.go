package check

import (
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/complete"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// RegisterRule attaches `rule`: the registry texts of one rule or of all rules.
func RegisterRule(app *cli.App) {
	app.Attach("rule", cli.Spec{
		Args: []cli.Arg{
			{Dest: "id", Nargs: cli.Optional, Help: "rule ID such as okf/lifecycle/status (default: list every rule)"},
			cli.JSON(),
		},
		Handler: runRule,
	})
	complete.Attach([]string{"rule"}, "id", func(complete.Context) []complete.Candidate {
		out := make([]complete.Candidate, len(rules))
		for i := range rules {
			out[i] = complete.Candidate{Value: rules[i].ID, Description: rules[i].Summary}
		}
		return out
	})
}

// profile is OKF for a rule of the spec and local for a catalogue invariant.
func (r *Rule) profile() string {
	if strings.HasPrefix(r.ID, "okf/") {
		return "OKF"
	}
	return "local"
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// runRule prints the registry entry of one rule, or one line per rule in engine order: the
// validate.py code-to-rule table. It reads only the registry and needs no catalogue.
func runRule(_ string, a *cli.Args) (any, error) {
	list := rules
	if id := a.String("id"); id != "" {
		r := ruleByID(id)
		if r == nil {
			return nil, okferr.Newf(okferr.NotFound, "no rule %q; `okf rule` lists the rule IDs", id)
		}
		list = []Rule{*r}
	}
	if a.JSON {
		rows := make([]pyjson.Obj, len(list))
		for i := range list {
			r := &list[i]
			rows[i] = pyjson.O("id", r.ID, "severity", r.Severity, "profile", r.profile(), "spec", r.Spec,
				"code", r.Code, "summary", r.Summary, "fix", r.Fix)
		}
		return rows, nil
	}
	if a.String("id") != "" {
		r := &list[0]
		stdio.Printf("id:       %s\nseverity: %s\nprofile:  %s\nspec:     %s\ncode:     %s\nsummary:  %s\nfix:      %s\n",
			r.ID, r.Severity, r.profile(), dash(r.Spec), dash(r.Code), r.Summary, r.Fix)
		return nil, nil
	}
	for i := range list {
		r := &list[i]
		stdio.Printf("%-34s %-8s %-7s %-5s %s\n", r.ID, r.Severity, dash(r.Spec), dash(r.Code), r.Summary)
	}
	return nil, nil
}
