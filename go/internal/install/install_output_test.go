package install

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/stdio"
)

// outputOf is what f prints to stdout.
func outputOf(f func()) string {
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	f()
	return out.String()
}

func TestPlanNamesWouldAndNextApplies(t *testing.T) {
	c, _ := legacyHome(t)
	steps := mcpSteps(c, harnesses, false)
	a := &cli.Args{Argv: []string{"install", "--only", "claude"}}
	out := outputOf(func() { render(c, steps, false, false); nextStep(a, steps, false) })
	if !strings.Contains(out, "  would update  ") {
		t.Errorf("plan rows lack `would update`:\n%s", out)
	}
	want := "\ninstall: would change 7 steps\nNext: okf install --only claude --apply\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("plan lacks %q:\n%s", want, out)
	}
}

func TestAppliedRunNamesRestart(t *testing.T) {
	c, _ := legacyHome(t)
	steps := applyMCP(t, c, false)
	out := outputOf(func() { render(c, steps, true, false); nextStep(&cli.Args{Argv: []string{"install"}}, steps, true) })
	want := "\ninstall: changed 7 steps\nNext: open a new shell and restart your agents\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("applied run lacks %q:\n%s", want, out)
	}
}
