package check_test

import (
	"strings"
	"testing"
)

// §5.1: provenance findings are warnings; a single mapping is a list of one (§11.2).
func TestProvenanceFindings(t *testing.T) {
	root := tree(t, map[string]string{
		"index.md":  index3 + "# B\n\nIntro.\n",
		"single.md": "---\ntype: Note\nsources:\n  resource: https://example.org/x\n  id: a\n---\nCites [^a].\n",
		"bad.md": "---\ntype: Note\nsources:\n  - title: no resource\n  - id: x\n    resource: https://example.org/x\n    usage_count: 3\n" +
			"  - id: x\n    resource: https://example.org/y\n    usage_window: {from: 2026-01-01T00:00:00Z}\n---\nCites [^x], [^gone] and [^gone] again; `[^code]` is code.\n\n```\n[^fenced]\n```\n",
	})
	out, code := run(t, root, "--strict")
	got := findings(out)
	count := map[string]int{}
	for _, g := range got {
		count[g]++
	}
	for want, n := range map[string]int{
		"WARNING okf/provenance/source-resource bad.md": 1,
		"WARNING okf/provenance/source-id bad.md":       1,
		"WARNING okf/provenance/footnote bad.md":        1,
		"WARNING okf/provenance/usage-count bad.md":     1,
		"WARNING okf/provenance/usage-window bad.md":    1,
	} {
		if count[want] != n {
			t.Errorf("%q occurs %d times, want %d in %v", want, count[want], n, got)
		}
	}
	for _, g := range got {
		if strings.Contains(g, " single.md") || strings.HasPrefix(g, "ERROR") {
			t.Errorf("unexpected finding %q", g)
		}
	}
	if !strings.Contains(out, "[^gone]") || strings.Contains(out, "[^fenced]") || strings.Contains(out, "[^code]") {
		t.Errorf("footnote messages:\n%s", out)
	}
	if code == 0 {
		t.Errorf("--strict with warnings must fail")
	}
}
