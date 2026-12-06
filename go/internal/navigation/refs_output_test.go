package navigation_test

import "testing"

func TestRefsTablesSummaryAndNextOnMissingLink(t *testing.T) {
	root := refsTree(t, true, map[string]string{
		"cur/index.md": v03,
		"cur/a.md":     "# A\n[to b](b.md) and [gone](gone.md)\n",
		"cur/b.md":     "# B\n",
		"cur/c.md":     "# C\n[back](a.md)\n",
	})
	want := `Source    Link  Field
cur/c.md  a.md

Link     Target       Field  Status
b.md     cur/b.md            ok
gone.md  cur/gone.md         missing
refs: 1 inbound link, 2 outbound links
Next: okf check cur
`
	if got := refs(t, root, "cur/a.md"); got != want {
		t.Errorf("refs:\n%s\nwant:\n%s", got, want)
	}
	// Nothing missing: no Next line.
	if got, want := refs(t, root, "cur/c.md", "--out"), "Link  Target    Field  Status\na.md  cur/a.md         ok\nrefs: 1 outbound link\n"; got != want {
		t.Errorf("refs --out:\n%s\nwant:\n%s", got, want)
	}
}
