package move_test

import (
	"strings"
	"testing"
)

func TestMoveOutputNamesTheNextStep(t *testing.T) {
	root := tree(t, true, map[string]string{"cur/index.md": v03, "cur/a.md": fm, "cur/b.md": "---\ntype: Note\n---\nsee [a](a.md)\n"})
	out, _, err := run(t, root, "rename", "cur/a.md", "cur/c.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"would move   cur/a.md  ->  cur/c.md\n",
		"rename: would move 1 concept, rewrite 1 inbound link, 0 outbound links, 0 path fields, 0 wikilinks (0 skipped-ambiguous), 0 sync sources, reindex 1 bundle\nNext: okf rename cur/a.md cur/c.md --apply\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("preview lacks %q:\n%s", want, out)
		}
	}
	out, _, err = run(t, root, "rename", "cur/a.md", "cur/c.md", "--apply")
	if err != nil {
		t.Fatal(err)
	}
	if want := "rename: moved 1 concept, reindexed 0 index files across: cur\nNext: okf check\n"; !strings.HasSuffix(out, want) {
		t.Errorf("applied run lacks %q:\n%s", want, out)
	}
	out, _, err = run(t, root, "archive", "cur/c")
	if err != nil {
		t.Fatal(err)
	}
	if want := "\nNext: okf archive cur/c --apply\n"; !strings.HasSuffix(out, want) {
		t.Errorf("archive preview lacks %q:\n%s", want, out)
	}
}
