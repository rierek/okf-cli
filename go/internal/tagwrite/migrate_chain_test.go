package tagwrite_test

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// The paths step checks the resources the sources step writes in the same run: the findings of the
// dry-run are those of a fresh dry-run after the apply, and a resource only the legacy reading resolves is
// written in the 0.3 form at once.
func TestMigrateChainsPathChecksOverSources(t *testing.T) {
	cited := "---\ntype: Note\n---\nBody.\n\n## Sources\n\n- [Policy](/c/policy.md) and `nowhere/data.csv`\n- [Note](dir/other.md)\n- https://example.org/a\n"
	root := migrateCatalogue(t, "", map[string]string{
		"c/index.md": legacyRoot, "c/policy.md": fm + "x\n", "c/dir/other.md": fm + "x\n", "c/a.md": cited, "c/dir/b.md": cited,
	}, "a@b.c")
	pathFindings := func(r migrateReport) (out []string) {
		for _, f := range r.Findings {
			if f.Step == "paths" {
				out = append(out, f.Path+" "+f.Kind+" "+f.Detail)
			}
		}
		sort.Strings(out)
		return out
	}
	dry := migrate(t, root, "--actor", "*=human:a")
	want := pathFindings(dry)
	if len(want) != 2 || !strings.Contains(want[0], `sources[1].resource "nowhere/data.csv"`) && !strings.Contains(want[1], `sources[1].resource "nowhere/data.csv"`) {
		t.Fatalf("dry-run path findings: %v", want)
	}
	migrate(t, root, "--actor", "*=human:a", "--apply")
	if got := pathFindings(migrate(t, root, "--actor", "*=human:a")); !reflect.DeepEqual(got, want) {
		t.Errorf("findings after the apply:\n%v\nwant\n%v", got, want)
	}
	// the legacy catalogue form was written in the 0.3 form in the same run
	if got := read1(t, root, "c/a.md"); !strings.Contains(got, "resource: /policy.md") || strings.Contains(got, "resource: /c/policy.md") {
		t.Errorf("c/a.md:\n%s", got)
	}
	if again := migrate(t, root, "--actor", "*=human:a"); len(again.Files) != 0 {
		t.Errorf("a second run plans %d file(s)", len(again.Files))
	}
}
