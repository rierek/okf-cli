package move

import (
	"strings"
	"testing"
)

func TestSyncSourceTextSkipsCodeQuotes(t *testing.T) {
	m := "<!-- okf:sync id=a source=/kc/o.md hash=abcdef012345 -->"
	text := "```\n" + m + "\n```\n`" + m + "`\n" + m + "\n"
	got, n := syncSourceText(text, "/kc/o.md", "/kc/n.md")
	want := "```\n" + m + "\n```\n`" + m + "`\n<!-- okf:sync id=a source=/kc/n.md hash=abcdef012345 -->\n"
	if n != 1 || got != want {
		t.Fatalf("n=%d got %q", n, got)
	}
}

// The frontmatter is no code: a fence line in a block scalar there must not hide a real block below.
func TestSyncSourceTextIgnoresFenceLineInFrontmatter(t *testing.T) {
	m := "<!-- okf:sync id=a source=/kc/o.md hash=abcdef012345 -->"
	text := "---\ntype: Note\ndescription: |\n  ```\n---\n" + m + "\n"
	got, n := syncSourceText(text, "/kc/o.md", "/kc/n.md")
	if n != 1 || !strings.Contains(got, "source=/kc/n.md") {
		t.Fatalf("n=%d got %q", n, got)
	}
}
