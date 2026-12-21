package check_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/commands"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/wikisync"
)

// testApp is the full command tree, built once: the completers register in a process-wide table.
var testApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	commands.Register(app)
	return app
})

// run is `okf check <args>` against the root, as cmd/okf runs it: stdout and the exit code.
func run(t *testing.T, root string, args ...string) (string, int) {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"check"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	call := func() (any, error) { return parsed.Handler(root, parsed.Args) }
	if parsed.Args.JSON {
		code := envelope.Run(parsed.Args.Name(), call)
		return out.String(), code
	}
	if _, err := call(); err != nil {
		return out.String(), okferr.As(err).Code()
	}
	return out.String(), 0
}

// tree writes the files (path relative to a fresh root, text) and returns the root.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const (
	gen    = "generated: { by: human:erik, at: 2026-12-01T00:00:00Z }\n"
	index3 = "---\nokf_version: \"0.3\"\n---\n"
)

func concept(extra string) string { return "---\ntype: Note\n" + gen + extra + "---\nBody.\n" }

// findings of the text report, as "SEVERITY RULE path": the rows of the grouped tables, each under
// the header `RULE (severity, n)` of its group, in report order.
func findings(out string) []string {
	var got []string
	var rule, severity string
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) == 3 && strings.HasPrefix(f[1], "(") && strings.HasSuffix(f[1], ",") && strings.HasSuffix(f[2], ")"):
			rule, severity = f[0], strings.ToUpper(strings.Trim(f[1], "(,"))
		case strings.HasPrefix(l, "  ") && len(f) >= 2 && f[0] != "PATH" && rule != "":
			got = append(got, severity+" "+rule+" "+f[0])
		case l == "":
			rule = ""
		}
	}
	return got
}

func has(got []string, want string) bool {
	for _, g := range got {
		if g == want {
			return true
		}
	}
	return false
}

func noKC(t *testing.T, got []string) {
	t.Helper()
	for _, g := range got {
		if strings.Contains(g, " kc/") {
			t.Errorf("kc/ finding %q", g)
		}
	}
}

// Criterion 1: a single bundle without marker gets okf/ findings and no kc/ finding.
func TestSingleBundleRunsOnlyOKFRules(t *testing.T) {
	root := tree(t, map[string]string{
		"index.md": index3,
		"a.md":     concept("status: bogus\ntags: [x]\n"),
		"b.md":     "---\ntype: Note\ntype: Note\n---\n",
	})
	out, code := run(t, root)
	got := findings(out)
	if !has(got, "WARNING okf/lifecycle/status a.md") || !has(got, "ERROR okf/frontmatter/duplicate-key b.md") || code == 0 {
		t.Errorf("exit %d, findings %v\n%s", code, got, out)
	}
	noKC(t, got)
}

// Criterion 2: a 0.2 or undeclared bundle gets one info finding that names okf migrate.
func TestLegacyBundleGetsOneInfo(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":     "",
		"old/index.md":  "---\nokf_version: \"0.2\"\n---\n",
		"old/a.md":      concept(""),
		"none/index.md": "---\ndescription: d\n---\n",
		"none/a.md":     concept(""),
		"cur/index.md":  index3,
		"cur/a.md":      concept(""),
	})
	out, code := run(t, root)
	got := findings(out)
	if !has(got, "INFO okf/bundle/version old/index.md") || !has(got, "INFO okf/bundle/version none/index.md") {
		t.Errorf("findings %v", got)
	}
	n := 0
	for _, g := range got {
		if strings.HasPrefix(g, "INFO okf/bundle/version") {
			n++
		}
	}
	if n != 2 || !strings.Contains(out, "okf migrate") || code != 0 {
		t.Errorf("exit %d, %d version findings\n%s", code, n, out)
	}
}

// Criterion 3: a newer version is checked best effort with the same okf/ rules.
func TestNewerBundleIsCheckedBestEffort(t *testing.T) {
	root := tree(t, map[string]string{
		"index.md": "---\nokf_version: \"0.4\"\n---\n",
		"a.md":     concept("status: bogus\n"),
	})
	out, _ := run(t, root)
	got := findings(out)
	if !has(got, "INFO okf/bundle/version index.md") || !strings.Contains(out, "best effort") ||
		!has(got, "WARNING okf/lifecycle/status a.md") {
		t.Errorf("findings %v\n%s", got, out)
	}
}

// Criterion 4: an external bundle of a catalogue gets no kc/ finding, a local one does.
func TestExternalBundleGetsNoKCFindings(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":    "external = [\"ext\"]\n",
		"own/index.md": index3,
		"own/a.md":     concept("tags: [x]\n"),
		"ext/index.md": index3,
		"ext/a.md":     concept("tags: [x]\n"),
	})
	out, _ := run(t, root)
	got := findings(out)
	if !has(got, "WARNING kc/frontmatter/tags-block-form own/a.md") {
		t.Errorf("no kc/ finding for the local bundle: %v", got)
	}
	for _, g := range got {
		if strings.Contains(g, " ext/") && strings.Contains(g, " kc/") {
			t.Errorf("kc/ finding for the external bundle: %q", g)
		}
	}
}

// Criterion 5: files under _ and assets/ get okf/ findings but no kc/ finding.
func TestStagingFilesGetOnlyOKFFindings(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":        "",
		"b/index.md":       index3,
		"b/_inbox/bad.md":  "---\nkey: [unclosed\n---\nBody\n",
		"b/assets/bad.md":  "---\nkey: [unclosed\n---\nBody\n",
		"b/_inbox/tags.md": concept("tags: [x]\n"),
		"b/.dot/hidden.md": "---\nkey: [unclosed\n---\n",
	})
	out, _ := run(t, root)
	got := findings(out)
	for _, want := range []string{"ERROR okf/frontmatter/parseable b/_inbox/bad.md", "ERROR okf/frontmatter/parseable b/assets/bad.md"} {
		if !has(got, want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	for _, g := range got {
		if strings.Contains(g, "/_inbox/") && strings.Contains(g, " kc/") || strings.Contains(g, "/assets/") && strings.Contains(g, " kc/") {
			t.Errorf("kc/ finding on a staging file: %q", g)
		}
		if strings.Contains(g, ".dot") {
			t.Errorf("finding on a dot path: %q", g)
		}
	}
}

// Criterion 6: info never counts, also under --strict.
func TestInfoNeverCounts(t *testing.T) {
	clean := tree(t, map[string]string{
		"index.md": "---\nokf_version: \"0.4\"\n---\n", // newer than the checker: an info finding only
		"a.md":     concept(""),
	})
	out, code := run(t, clean, "--strict")
	if code != 0 || !strings.Contains(out, " info ") || !strings.Contains(out, "0 violations") {
		t.Errorf("only info: exit %d\n%s", code, out)
	}
	mixed := tree(t, map[string]string{
		".okf.toml":  "",
		"a/index.md": "---\ndescription: d\n---\n",
		"a/x.md":     concept(""),
		"z/index.md": index3,
		"z/y.md":     concept("tags: [t]\n"),
	})
	_, code = run(t, mixed)
	if code != 0 {
		t.Errorf("exit %d", code)
	}
	_, code = run(t, mixed, "--strict")
	if code == 0 {
		t.Error("--strict ignored the warning")
	}
}

// Criterion 7: a JSON row carries the spec section and fix hint of its rule.
func TestJSONRowsCarrySpecAndFix(t *testing.T) {
	root := tree(t, map[string]string{
		"index.md": index3,
		"a.md":     concept("status: bogus\n"),
	})
	out, _ := run(t, root, "--json")
	var env struct {
		Data struct {
			Findings []map[string]string
		}
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, f := range env.Data.Findings {
		if f["rule"] == "okf/lifecycle/status" {
			if f["spec"] != "§5.4" || f["fix"] == "" || f["profile"] != "OKF" {
				t.Errorf("row %v", f)
			}
			return
		}
	}
	t.Errorf("no status finding in %s", fmt.Sprint(env.Data.Findings))
}

// §8.1: a bundle-root description in the frontmatter satisfies kc/asset/entry-file-description.
func TestFrontmatterDescriptionIsNoMissingIntro(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":      "",
		"fm/index.md":    "---\ndescription: Scope of the bundle.\n---\n# Fm\n",
		"fm/a.md":        concept(""),
		"plain/index.md": "---\nokf_version: \"0.3\"\n---\n# Plain\n",
		"plain/a.md":     concept(""),
	})
	out, _ := run(t, root)
	got := findings(out)
	if has(got, "WARNING kc/asset/entry-file-description fm") || !has(got, "WARNING kc/asset/entry-file-description plain") {
		t.Errorf("findings %v\n%s", got, out)
	}
}

// A target in `_archive/<name>` belongs to that bundle: its version decides the info finding, and a
// 0.3 bundle gets none (no false "declares no okf_version").
func TestArchiveTargetUsesItsBundle(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":             "",
		"_archive/cur/index.md": index3,
		"_archive/cur/a.md":     concept(""),
		"_archive/old/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"_archive/old/a.md":     concept(""),
		"live/index.md":         index3,
		"live/a.md":             concept(""),
	})
	versions := func(target string) []string {
		out, _ := run(t, root, target)
		var got []string
		for _, g := range findings(out) {
			if strings.Contains(g, "okf/bundle/version") {
				got = append(got, g)
			}
		}
		return got
	}
	if got := versions("_archive/cur"); len(got) != 0 {
		t.Errorf("0.3 archived bundle: %v", got)
	}
	if got := versions("_archive/old"); len(got) != 1 || got[0] != "INFO okf/bundle/version _archive/old/index.md" {
		t.Errorf("0.2 archived bundle: %v", got)
	}
	if got := versions("_archive"); len(got) != 0 {
		t.Errorf("the archive directory is no bundle: %v", got)
	}
}

// A relative root gives the same findings as an absolute one.
func TestRelativeRoot(t *testing.T) {
	parent := tree(t, map[string]string{
		"cat/.okf.toml":    "",
		"cat/old/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"cat/old/a.md":     concept("status: bogus\n"),
		"cat/cur/index.md": index3,
		"cat/cur/a.md":     concept(""),
	})
	want, _ := run(t, filepath.Join(parent, "cat"))
	t.Chdir(parent)
	got, _ := run(t, "cat")
	if got != want || !strings.Contains(got, " info ") || !strings.Contains(got, "okf/lifecycle/status") {
		t.Errorf("relative root:\n%s\nabsolute root:\n%s", got, want)
	}
}

// Every finding names its profile: kc/ rules are local, okf/ rules are OKF.
func TestJSONFindingNamesLocalProfile(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":    "",
		"own/index.md": index3,
		"own/a.md":     concept("tags: [x]\n"),
	})
	out, _ := run(t, root, "--json")
	var env struct {
		Data struct {
			Findings []map[string]string
			Summary  []map[string]any
		}
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	seen := false
	for _, f := range env.Data.Findings {
		if strings.HasPrefix(f["rule"], "kc/") {
			seen = true
			if f["profile"] != "local" {
				t.Errorf("row %v", f)
			}
		}
	}
	if !seen {
		t.Fatalf("no kc/ finding: %s", out)
	}
	for _, s := range env.Data.Summary {
		if strings.HasPrefix(s["rule"].(string), "kc/") && s["profile"] != "local" {
			t.Errorf("summary %v", s)
		}
	}
}

// An unclosed fence runs to the end of the page: a sync block behind it is code to every scanner and
// would go stale without a report, so check reports the page.
func TestUnclosedFenceInPageWithSyncMarkersIsReported(t *testing.T) {
	block := "<!-- okf:sync id=r source=/a/o.md hash=" + wikisync.SyncHash("P") + " -->\n<!-- okf:sync-body -->\nP\n<!-- /okf:sync -->\n"
	root := tree(t, map[string]string{
		".okf.toml":  "",
		"a/index.md": index3,
		"a/o.md":     concept("") + "\n<!-- okf:canon id=r -->\nP\n<!-- /okf:canon -->\n",
		"a/open.md":  concept("") + "\n```bash\nrun it\n\n" + block,
		"a/ok.md":    concept("") + "\n```bash\nrun it\n```\n\n" + block,
	})
	got := findings(func() string { out, _ := run(t, root); return out }())
	if !has(got, "ERROR kc/sync/block a/open.md") {
		t.Errorf("unclosed fence not reported: %v", got)
	}
	if has(got, "ERROR kc/sync/block a/ok.md") {
		t.Errorf("closed fence reported: %v", got)
	}
}
