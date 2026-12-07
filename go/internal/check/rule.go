package check

import (
	"strings"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/complete"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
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
	listing := a.String("id") == ""
	if a.JSON {
		if listing {
			envelope.Next("okf rule <id>")
		}
		rows := make([]pyjson.Obj, len(list))
		for i := range list {
			r := &list[i]
			rows[i] = pyjson.O("id", r.ID, "severity", r.Severity, "profile", r.profile(), "spec", r.Spec,
				"code", r.Code, "summary", r.Summary, "fix", r.Fix)
		}
		return rows, nil
	}
	paint := textout.Stdout()
	if !listing {
		r := &list[0]
		stdio.Print(textout.Block([][2]string{{"id", r.ID}, {"severity", paint(r.Severity)}, {"profile", r.profile()},
			{"spec", dash(r.Spec)}, {"code", dash(r.Code)}, {"summary", r.Summary}, {"fix", r.Fix}}))
		return nil, nil
	}
	rows := make([][]string, len(list))
	for i := range list {
		r := &list[i]
		rows[i] = []string{r.ID, paint(r.Severity), r.profile(), dash(r.Spec), dash(r.Code), r.Summary}
	}
	stdio.Print(textout.Table([]string{"Rule", "Severity", "Profile", "Spec", "Code", "Summary"}, rows))
	stdio.Printf("rule: %s\n", textout.Plural(len(list), "rule", "rules"))
	envelope.Next("okf rule <id>")
	return nil, nil
}
