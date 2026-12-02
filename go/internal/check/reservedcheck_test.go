package check_test

import (
	"strings"
	"testing"
)

// §8, §9: reserved-file findings, and no finding for a type key at the bundle root.
func TestReservedFileFindings(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":      "",
		"b/index.md":     "---\nokf_version: \"0.3\"\ntype: Bundle\n---\n# B\n\nIntro.\n",
		"b/sub/index.md": "---\ntitle: Sub\n---\n# Sub\n",
		"b/sub/a.md":     concept(""),
		"b/log.md":       "---\ntitle: Log\n---\n## Intro\n## 2026-01-01\n## 2026-02-01\n## 2026-02-01\n## 2025-12-31\n",
		"b/sub/log.md":   "# Log\n\n## 2026-02-01\n\n## 2026-01-01\n",
	})
	out, code := run(t, root)
	got := findings(out)
	want := map[string]int{
		"ERROR okf/reserved/index-frontmatter b/sub/index.md": 1,
		"ERROR okf/reserved/log-frontmatter b/log.md":         1,
		"ERROR okf/reserved/log-heading b/log.md":             1,
		"WARNING okf/reserved/log-order b/log.md":             1, // 2026-02-01 follows 2026-01-01
	}
	count := map[string]int{}
	for _, g := range got {
		count[g]++
	}
	for k, n := range want {
		if count[k] != n {
			t.Errorf("%q occurs %d times, want %d in %v", k, count[k], n, got)
		}
	}
	for _, g := range got {
		if f := strings.Fields(g); f[len(f)-1] == "b/index.md" || f[len(f)-1] == "b/sub/log.md" {
			t.Errorf("unexpected finding %q (a type at the bundle root, an ordered log)", g)
		}
	}
	if code == 0 {
		t.Errorf("errors must fail the run, exit %d", code)
	}
}

// §8.1: one warning per bundle that lacks a root index.md, its frontmatter or okf_version.
func TestRootIndexFindings(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":      "",
		"none/a.md":      concept(""),
		"nofm/index.md":  "# N\n\nIntro.\n",
		"nofm/a.md":      concept(""),
		"nover/index.md": "---\ntitle: N\n---\n# N\n\nIntro.\n",
		"nover/a.md":     concept(""),
		"ok/index.md":    index3 + "# O\n\nIntro.\n",
		"ok/a.md":        concept(""),
	})
	out, _ := run(t, root)
	got := findings(out)
	for _, want := range []string{"WARNING okf/bundle/root-index none", "WARNING okf/bundle/root-index nofm/index.md", "WARNING okf/bundle/root-index nover/index.md"} {
		n := 0
		for _, g := range got {
			if g == want {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%q occurs %d times in %v", want, n, got)
		}
	}
	for _, g := range got {
		if strings.Contains(g, "root-index") && strings.Contains(g, "ok/") {
			t.Errorf("finding for a declaring bundle: %q", g)
		}
	}
}

// A target `_archive` lies in no bundle: the index.md of each archived bundle is a bundle-root index,
// never an index below the root, and no root-index rule judges it.
func TestArchiveScopeKeepsItsRootIndexes(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":                  "",
		"live/index.md":              index3 + "# L\n\nIntro.\n",
		"live/a.md":                  concept(""),
		"_archive/one/index.md":      index3 + "# One\n\nIntro.\n",
		"_archive/one/a.md":          concept(""),
		"_archive/two/index.md":      index3 + "# Two\n\nIntro.\n",
		"_archive/two/sub/b.md":      concept(""),
		"_archive/two/sub/index.md":  "# Sub\n",
		"_archive/two/deep/index.md": "---\ntitle: Deep\n---\n\n# Deep\n",
		"_archive/two/deep/c.md":     concept(""),
	})
	out, _ := run(t, root, "_archive")
	if !has(findings(out), "ERROR okf/reserved/index-frontmatter _archive/two/deep/index.md") {
		t.Errorf("a sub-index with frontmatter is not reported under the archive scope\n%s", out)
	}
	for _, g := range findings(out) {
		if strings.Contains(g, "okf/reserved/index-frontmatter") && !strings.Contains(g, "deep/index.md") || strings.Contains(g, "okf/bundle/root-index") ||
			strings.Contains(g, "okf/frontmatter/") {
			t.Errorf("unexpected finding %q\n%s", g, out)
		}
	}
}
