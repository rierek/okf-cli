package check_test

import (
	"strings"
	"testing"
)

// countOf counts the findings that start with the prefix `SEV rule path`.
func countOf(got []string, prefix string) int {
	n := 0
	for _, g := range got {
		if g == prefix {
			n++
		}
	}
	return n
}

// §6.1 and the catalogue functions: an own 0.3 bundle gets the §6 reading, a 0.2 bundle the legacy
// catalogue-root reading with an info finding, a link into another bundle that is missing a
// kc/ warning, and an external bundle nothing.
func TestBodyLinkFindings(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":    "external = [\"ext\"]\n",
		"new/index.md": index3 + "# N\n\nIntro.\n",
		"new/b.md":     "---\ntype: Recipe\n---\n",
		"new/a.md": "---\ntype: Note\n---\n\n[ok](b.md) [gone](gone.md) [rooted](/other/b.md) [there](../old/b.md) " +
			"[nowhere](../old/gone.md) [site](https://x.org/y.md) ![img](nope.png)\n",
		"old/index.md": "---\nokf_version: \"0.2\"\n---\n# O\n\nIntro.\n",
		"old/b.md":     "---\ntype: Recipe\n---\n",
		"old/a.md":     "---\ntype: Note\n---\n\n[legacy](/new/b.md) [own](/old/b.md) [gone](/old/gone.md)\n",
		"ext/index.md": "---\ntitle: E\n---\n# E\n\nIntro.\n",
		"ext/a.md":     "---\ntype: Note\n---\n\n[out](../new/b.md) [gone](../new/gone.md) [in](gone.md)\n",
		"other/b.md":   "---\ntype: Note\n---\n",
	})
	out, _ := run(t, root)
	got := findings(out)
	for want, n := range map[string]int{
		"WARNING okf/link/resolves new/a.md":        2, // gone.md and /other/b.md: a 0.3 `/` link is rooted at the bundle
		"WARNING kc/link/resolves new/a.md":         1, // ../old/gone.md; ../old/b.md exists
		"INFO kc/link/legacy-link old/a.md":         2, // /new/b.md and /old/b.md hold only from the catalogue root
		"WARNING okf/link/resolves old/a.md":        1, // /old/gone.md
		"WARNING okf/link/resolves ext/a.md":        1, // gone.md only: a link out of an external bundle is never read
		"WARNING kc/link/resolves ext/a.md":         0,
		"INFO kc/link/legacy-link ext/a.md":         0,
		"WARNING okf/link/resolves old/b.md":        0,
		"WARNING kc/link/crosslink-format old/a.md": 0,
	} {
		if c := countOf(got, want); c != n {
			t.Errorf("%q occurs %d times, want %d in %s", want, c, n, strings.Join(got, "\n"))
		}
	}
}
