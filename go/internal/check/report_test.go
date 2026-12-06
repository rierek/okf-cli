package check_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// update rewrites the golden file: go test ./internal/check -run TestReport -update
var update = flag.Bool("update", false, "rewrite testdata/report.golden")

// severalRules is a catalogue with errors, a warning and a legacy bundle: three severities, three
// counts, and the one rule that names a next step.
func severalRules(t *testing.T) string {
	return tree(t, map[string]string{
		".okf.toml":    "",
		"a/index.md":   index3,
		"a/dup1.md":    "---\ntype: Note\ntype: Note\n---\n",
		"a/dup2.md":    "---\ntype: Note\ntitle: A\ntitle: B\n---\n",
		"a/status.md":  concept("status: bogus\n"),
		"old/index.md": "---\nokf_version: \"0.2\"\n---\n",
	})
}

// The text report is a summary table, the findings grouped by rule, the next step and the totals,
// the same for a pipe as for a terminal: no escape sequence.
func TestReportLayoutGolden(t *testing.T) {
	out, code := run(t, severalRules(t))
	if code != 4 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if strings.Contains(out, "\x1b") {
		t.Errorf("escape sequence in the report:\n%q", out)
	}
	path := filepath.Join("testdata", "report.golden")
	if *update {
		if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden missing, rewrite with -update: %v", err)
	}
	if out != string(want) {
		t.Errorf("report differs from %s (rewrite with -update).\n--- got ---\n%s\n--- want ---\n%s", path, out, want)
	}
}

// --json adds one row per rule (rule, severity, count, fix) to data, errors first and then the most findings, and keeps
// the list of findings.
func TestReportJSONSummary(t *testing.T) {
	out, code := run(t, severalRules(t), "--json")
	if code != 4 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	var env struct {
		Data struct {
			Findings []map[string]any `json:"findings"`
			Summary  []struct {
				Rule, Severity, Fix string
				Count               int
			} `json:"summary"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	sevRank := map[string]int{"error": 0, "warning": 1, "info": 2}
	want := map[string]int{"okf/frontmatter/duplicate-key": 2, "okf/lifecycle/status": 1, "okf/bundle/version": 1}
	got := map[string]int{}
	for i, s := range env.Data.Summary {
		got[s.Rule] = s.Count
		if s.Fix == "" || s.Severity == "" || (i > 0 && sevRank[s.Severity] < sevRank[env.Data.Summary[i-1].Severity]) {
			t.Errorf("row %d: %+v", i, s)
		}
	}
	for rule, n := range want {
		if got[rule] != n {
			t.Errorf("%s: count %d, want %d (summary %+v)", rule, got[rule], n, env.Data.Summary)
		}
	}
	total := 0
	for _, n := range got {
		total += n
	}
	if total != len(env.Data.Findings) {
		t.Errorf("summary counts %d, findings %d", total, len(env.Data.Findings))
	}
	// findings run errors, warnings, info; within a severity by path
	for i := 1; i < len(env.Data.Findings); i++ {
		p, c := env.Data.Findings[i-1], env.Data.Findings[i]
		if sevRank[p["severity"].(string)] > sevRank[c["severity"].(string)] ||
			p["severity"] == c["severity"] && p["path"].(string) > c["path"].(string) {
			t.Errorf("findings out of order at %d: %v then %v", i, p, c)
		}
	}
	if _, ok := env.Data.Findings[0]["path"]; !ok {
		t.Errorf("finding row lost its fields: %v", env.Data.Findings[0])
	}
}

// A run without a counting finding keeps the line `OK — 0 violations` as its last line.
func TestReportOKLine(t *testing.T) {
	out, code := run(t, tree(t, map[string]string{"index.md": index3, "a.md": concept("")}))
	if code != 0 || out != "OK — 0 violations\n" {
		t.Errorf("exit %d\n%q", code, out)
	}
}

// The totals line names the severities that count in parentheses; --strict counts the warnings too.
// It is the last content line: only the Next step follows.
func TestReportTotalsLine(t *testing.T) {
	root := severalRules(t)
	for args, want := range map[string]string{
		"":         "2 VIOLATIONS (2 errors) · also listed: 5 warnings, 1 info\n",
		"--strict": "7 VIOLATIONS (2 errors, 5 warnings) · also listed: 1 info\n",
	} {
		var a []string
		if args != "" {
			a = []string{args}
		}
		out, _ := run(t, root, a...)
		if !strings.HasSuffix(out, want+"Next: okf migrate\n") {
			t.Errorf("%q: last line\n%s", args, out)
		}
	}
}
