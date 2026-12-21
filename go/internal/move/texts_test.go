package move

import "testing"

func TestSyncSourceTextSkipsCodeQuotes(t *testing.T) {
	m := "<!-- okf:sync id=a source=/kc/o.md hash=abcdef012345 -->"
	text := "```\n" + m + "\n```\n`" + m + "`\n" + m + "\n"
	got, n := syncSourceText(text, "/kc/o.md", "/kc/n.md")
	want := "```\n" + m + "\n```\n`" + m + "`\n<!-- okf:sync id=a source=/kc/n.md hash=abcdef012345 -->\n"
	if n != 1 || got != want {
		t.Fatalf("n=%d got %q", n, got)
	}
}
