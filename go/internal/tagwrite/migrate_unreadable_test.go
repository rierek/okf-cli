package tagwrite_test

import (
	"reflect"
	"strings"
	"testing"
)

// A file whose frontmatter does not parse is one finding `unreadable-frontmatter`, in the dry-run and
// in the apply alike, and its bytes stay.
func TestMigrateReportsUnreadableFrontmatter(t *testing.T) {
	bad := "---\ntype: Note\ndescription: has: a colon\ntimestamp: 2026-01-01\n---\n[l](/c/ok.md)\n"
	root := migrateCatalogue(t, "", map[string]string{
		"c/index.md": legacyRoot, "c/ok.md": fm + "x\n", "c/bad.md": bad, "c/sub/bad2.md": "---\nkey: [unclosed\n---\nx\n",
	}, "a@b.c")
	findings := func(r migrateReport) (out []string) {
		for _, f := range r.Findings {
			if f.Kind == "unreadable-frontmatter" {
				out = append(out, f.Path+" "+f.Step)
			}
		}
		return out
	}
	dry := migrate(t, root, "--actor", "*=human:a")
	applied := migrate(t, root, "--actor", "*=human:a", "--apply")
	want := []string{"c/bad.md frontmatter", "c/sub/bad2.md frontmatter"}
	if got := findings(dry); !reflect.DeepEqual(got, want) {
		t.Errorf("dry-run findings = %v, want %v", got, want)
	}
	if got := findings(applied); !reflect.DeepEqual(got, want) {
		t.Errorf("apply findings = %v, want %v", got, want)
	}
	if got := read1(t, root, "c/bad.md"); got != bad {
		t.Errorf("c/bad.md changed:\n%s", got)
	}
	if got := read1(t, root, "c/sub/bad2.md"); !strings.HasPrefix(got, "---\nkey: [unclosed") {
		t.Errorf("c/sub/bad2.md changed:\n%s", got)
	}
}
