package check_test

import (
	"strings"
	"testing"
)

// The Next line advises `okf migrate` only when a bundle with a version finding is one that migrate
// moves to 0.3: a bundle held back by an ambiguous link stays legacy after a run, so the line would
// advise a command that plans nothing.
func TestReportAdvisesMigrateOnlyWhenItBumps(t *testing.T) {
	legacy := "---\nokf_version: \"0.2\"\n---\n"
	for _, tc := range []struct {
		name  string
		files map[string]string
		args  []string
		next  bool
	}{
		{"clean legacy bundle", map[string]string{"old/index.md": legacy, "old/a.md": concept("")}, nil, true},
		{"ambiguous link blocks", map[string]string{
			"amb/index.md": legacy, "amb/a.md": concept("") + "[x](/sib/c.md)\n", "amb/sib/c.md": concept(""),
			"sib/index.md": index3, "sib/c.md": concept(""),
		}, nil, false},
		{"one clean bundle among blocked", map[string]string{
			"old/index.md": legacy, "old/a.md": concept(""),
			"amb/index.md": legacy, "amb/a.md": concept("") + "[x](/sib/c.md)\n", "amb/sib/c.md": concept(""),
			"sib/index.md": index3, "sib/c.md": concept(""),
		}, nil, true},
		{"checked bundle blocked, another clean", map[string]string{
			"old/index.md": legacy, "old/a.md": concept(""),
			"amb/index.md": legacy, "amb/a.md": concept("") + "[x](/sib/c.md)\n", "amb/sib/c.md": concept(""),
			"sib/index.md": index3, "sib/c.md": concept(""),
		}, []string{"amb"}, false},
		{"external bundle is not migrated", map[string]string{
			".okf.toml": "external = [\"e\"]\n", "e/index.md": legacy, "e/a.md": concept(""),
		}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := tc.files
			if _, ok := files[".okf.toml"]; !ok {
				files[".okf.toml"] = ""
			}
			out, _ := run(t, tree(t, files), tc.args...)
			if !strings.Contains(out, "okf/bundle/version") {
				t.Fatalf("no version finding:\n%s", out)
			}
			if got := strings.Contains(out, "Next: okf migrate"); got != tc.next {
				t.Errorf("Next: okf migrate shown %v, want %v\n%s", got, tc.next, out)
			}
		})
	}
}
