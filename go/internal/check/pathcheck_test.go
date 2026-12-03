package check_test

import (
	"strings"
	"testing"
)

// §6.2: path fields of a v0.3 bundle resolve per §6 only; the okf-cli legacy catalogue reading of a
// 0.2 bundle gives no finding, and superseded_by names a concept of any type.
func TestPathFieldFindings(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":      "",
		"new/index.md":   index3 + "# N\n\nIntro.\n",
		"new/b.md":       "---\ntype: Recipe\n---\n",
		"new/a.md":       "---\ntype: Note\nsuperseded_by: b.md\nstatus: deprecated\nresource: b.md\n---\n",
		"cur/index.md":   index3 + "# C\n\nIntro.\n",
		"cur/a.md":       "---\ntype: Note\nresource: /new/b.md\n---\n",
		"old/index.md":   "---\nokf_version: \"0.2\"\n---\n# O\n\nIntro.\n",
		"old/a.md":       "---\ntype: Note\nresource: /new/b.md\n---\n",
		"old/sub/c.md":   "---\ntype: Note\nresource: a.md\n---\n",
		"old/other.md":   "---\ntype: Note\nresource: https://example.org/x\nsuperseded_by: //host/y\n---\n",
		"old/outside.md": "---\ntype: Note\nresource: ../../../outside.md\n---\n",
	})
	out, _ := run(t, root)
	got := findings(out)
	for want, n := range map[string]int{
		"WARNING okf/link/path-field cur/a.md":              1, // §6 only: /new/b.md is no file of bundle cur
		"WARNING okf/link/path-field-fallback old/sub/c.md": 1,
	} {
		c := 0
		for _, g := range got {
			if g == want {
				c++
			}
		}
		if c != n {
			t.Errorf("%q occurs %d times, want %d in %v", want, c, n, got)
		}
	}
	for _, g := range got {
		for _, bad := range []string{"new/a.md", "new/b.md", "old/a.md", "old/other.md", "old/outside.md"} {
			if strings.HasSuffix(g, " "+bad) && strings.Contains(g, "path-field") {
				t.Errorf("unexpected finding %q", g)
			}
		}
	}
}
