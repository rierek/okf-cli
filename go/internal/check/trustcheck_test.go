package check_test

import (
	"strings"
	"testing"
	"time"

	"nas/volume1/data/git/okf-tools/go/internal/check"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

func pinClock(t *testing.T, at string) {
	t.Helper()
	instant, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	spec.PinClock(instant)
	t.Cleanup(func() { spec.PinClock(time.Time{}) })
}

// §5.5: a passed stale_after is information at the run's clock, and --as-of moves the clock.
func TestStaleAfterIsInformationAtTheClock(t *testing.T) {
	root := tree(t, map[string]string{
		"index.md": index3 + "# B\n\nIntro.\n",
		"a.md":     "---\ntype: Note\nstale_after: 2026-11-30\n---\n",
	})
	pinClock(t, "2026-12-01T00:00:00Z")
	out, code := run(t, root, "--strict")
	if !has(findings(out), "INFO okf/lifecycle/stale-after a.md") || code != 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
	pinClock(t, "2026-11-29T00:00:00Z")
	if out, _ := run(t, root); strings.Contains(out, "stale-after") {
		t.Errorf("a clock before stale_after gives a finding:\n%s", out)
	}
}

// §7: any scheme names an actor; trust values that do not read are warnings, never errors.
func TestTrustFindingsAreWarnings(t *testing.T) {
	root := tree(t, map[string]string{
		"index.md": index3 + "# B\n\nIntro.\n",
		"ok.md":    "---\ntype: Note\ngenerated: {by: 'team:fpa', at: 2026-06-30T10:00:00Z}\nverified: {by: 'urn:x', at: 2026-07-01T10:00:00Z}\n---\n",
		"bad.md":   "---\ntype: Note\ngenerated: {by: nobody, at: 2026-06-30}\nverified: {by: human:a}\nstatus: odd\nsuperseded_by: ok.md\n---\n",
	})
	out, code := run(t, root, "--strict")
	got := findings(out)
	for _, want := range []string{
		"WARNING okf/format/actor bad.md", "WARNING okf/format/date-only bad.md", "WARNING okf/trust/verified bad.md",
		"WARNING okf/lifecycle/status bad.md", "WARNING okf/lifecycle/superseded-by bad.md",
	} {
		if !has(got, want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	for _, g := range got {
		if strings.HasPrefix(g, "ERROR") || strings.Contains(g, " ok.md") {
			t.Errorf("unexpected finding %q", g)
		}
	}
	if code == 0 {
		t.Errorf("--strict with warnings must fail")
	}
}

// D45: the drift check is a local rule and no spec rule.
func TestDriftIsALocalRule(t *testing.T) {
	var found bool
	for _, r := range check.Rules() {
		if r.ID == "okf/trust/drift" {
			t.Errorf("rule %s is still registered", r.ID)
		}
		found = found || r.ID == "kc/trust/drift"
	}
	if !found {
		t.Error("kc/trust/drift is not registered")
	}
}
