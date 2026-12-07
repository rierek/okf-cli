package check_test

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/check"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/stdio"
)

// rule is `okf rule <args>`: stdout and the exit code.
func rule(t *testing.T, args ...string) (string, int) {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"rule"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	call := func() (any, error) { return parsed.Handler("", parsed.Args) }
	if parsed.Args.JSON {
		code := envelope.Run(parsed.Args.Name(), call)
		return out.String(), code
	}
	if _, err := call(); err != nil {
		return err.Error(), okferr.As(err).Code()
	}
	return out.String(), 0
}

func TestRuleShowsOneEntry(t *testing.T) {
	out, code := rule(t, "okf/lifecycle/status")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, want := range []string{"id:        okf/lifecycle/status", "severity:  warning", "profile:   OKF", "spec:      §5.4", "code:      W105", "summary:   ", "fix:       "} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	out, _ = rule(t, "kc/tag/registered")
	if !strings.Contains(out, "profile:   local") || !strings.Contains(out, "spec:      -") {
		t.Errorf("local rule:\n%s", out)
	}
}

func TestRuleListsEveryRule(t *testing.T) {
	out, code := rule(t)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	rules := check.Rules()
	if code != 0 || len(lines) != len(rules)+3 { // header, rows, summary, Next
		t.Fatalf("exit %d, %d lines for %d rules", code, len(lines), len(rules))
	}
	if h := strings.Fields(lines[0]); strings.Join(h, " ") != "Rule Severity Profile Spec Code Summary" {
		t.Errorf("header = %q", lines[0])
	}
	for i, r := range rules {
		f := strings.Fields(lines[i+1])
		if f[0] != r.ID || f[1] != r.Severity {
			t.Errorf("line %d = %q, want rule %s", i+1, lines[i+1], r.ID)
		}
	}
	if got := lines[len(lines)-2:]; got[0] != "rule: "+strconv.Itoa(len(rules))+" rules" || got[1] != "Next: okf rule <id>" {
		t.Errorf("closing lines = %q", got)
	}
	if !strings.Contains(out, "okf/lifecycle/status") || !strings.Contains(out, "W105") {
		t.Error("the code-to-rule table lacks the status rule")
	}
}

func TestRuleJSON(t *testing.T) {
	out, code := rule(t, "--json")
	var env struct {
		Data []map[string]string
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil || code != 0 {
		t.Fatalf("exit %d: %v\n%s", code, err, out)
	}
	if len(env.Data) != len(check.Rules()) {
		t.Fatalf("%d rows", len(env.Data))
	}
	for _, row := range env.Data {
		for _, key := range []string{"id", "severity", "profile", "spec", "code", "summary", "fix"} {
			if _, ok := row[key]; !ok {
				t.Errorf("row %v lacks %q", row, key)
			}
		}
	}
	if env.Data[0]["id"] != check.Rules()[0].ID {
		t.Errorf("first row %v", env.Data[0])
	}
}

func TestRuleUnknownID(t *testing.T) {
	out, code := rule(t, "okf/nope")
	if want := okferr.As(okferr.New(okferr.NotFound, "x")).Code(); code != want || !strings.Contains(out, "`okf rule`") {
		t.Errorf("exit %d: %s", code, out)
	}
}
