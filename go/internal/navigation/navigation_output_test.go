package navigation_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/stdio"
)

// outputRoot is a one-bundle catalogue: `b` has no index file, `own` has one.
func outputRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range map[string]string{
		".okf.toml":    "",
		"b/alpha.md":   "---\ntype: Note\ndescription: First one\n---\n# Alpha\n\n## Setup\n\n## Usage\n",
		"b/beta.md":    "---\ntype: Runbook\ntitle: Beta page\n---\n# Beta\n",
		"own/index.md": "# Own index\n\nhand written\n",
		"own/x.md":     "---\ntype: Note\n---\n",
	} {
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

// navText runs `okf <args>` in text mode and returns stdout.
func navText(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(args)
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	if _, err := parsed.Handler(root, parsed.Args); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
}

func TestNavigationTextOutput(t *testing.T) {
	root := outputRoot(t)
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"list", []string{"list", "--where", "type = Note"},
			"Title  Type  Path     Description\n" +
				"alpha  Note  b/alpha  First one\n" +
				"x      Note  own/x\n" +
				"list: 2 concepts\n" +
				"Next: okf read <path>\n"},
		{"list-empty", []string{"list", "--where", "type = Nope"}, "list: 0 concepts\n"},
		{"index-catalogue", []string{"index"},
			"Bundle  Description\nb\nown     hand written\nindex: 2 bundles\nNext: okf index <bundle>\n"},
		{"index-full", []string{"index", "--full"},
			"bundle:       b\ndescription:\nconcepts:     2\ntypes:        Note, Runbook\ntags:\n\n" +
				"bundle:       own\ndescription:  hand written\nconcepts:     1\ntypes:        Note\ntags:\n\n" +
				"index: 2 bundles\nNext: okf index <bundle>\n"},
		{"index-synthesised", []string{"index", "b"},
			"# b\n\n* [alpha](alpha.md) [Note] - First one\n* [Beta page](beta.md) [Runbook]\nindex: 2 concepts\nNext: okf read <path>\n"},
		{"index-own-file", []string{"index", "own"}, "# Own index\n\nhand written\n\n"},
		{"toc", []string{"toc", "b/alpha"},
			"# alpha  [Note]\n- Setup\n- Usage\ntoc: 2 h2 headings\nNext: okf read b/alpha --section \"<heading>\"\n"},
		{"toc-empty", []string{"toc", "b/beta"}, "# Beta page  [Runbook]\ntoc: 0 h2 headings\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := navText(t, root, c.args...); got != c.want {
				t.Errorf("okf %v\n got: %q\nwant: %q", c.args, got, c.want)
			}
		})
	}
}

func TestVisualizeNextOpensFile(t *testing.T) {
	root := outputRoot(t)
	out := filepath.Join(t.TempDir(), "viz.html")
	want := "visualize: wrote " + out + " (2 nodes, 0 edges)\nNext: open " + out + " in a browser\n"
	if got := navText(t, root, "visualize", "b", "--out", out); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

// listsPath reports whether the list table has a row for path.
func listsPath(out, path string) bool {
	for _, line := range strings.Split(out, "\n") {
		if slices.Contains(strings.Fields(line), path) {
			return true
		}
	}
	return false
}

func TestRecentTextOutput(t *testing.T) {
	root := outputRoot(t)
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git unavailable: %v %s", err, out)
	}
	want := "Created        Type     Path\n" +
		"(uncommitted)  Note     b/alpha\n" +
		"(uncommitted)  Runbook  b/beta\n" +
		"recent: 2 of 3 concepts\n" +
		"Next: okf read <path>\n"
	if got := navText(t, root, "recent", "--limit", "2"); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

// A path with a space is one shell word in the Next step.
func TestTocNextQuotesThePath(t *testing.T) {
	root := outputRoot(t)
	if err := os.WriteFile(filepath.Join(root, "b", "sp ace.md"), []byte("---\ntype: Note\n---\n# Sp\n\n## One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "# sp ace  [Note]\n- One\ntoc: 1 h2 heading\nNext: okf read 'b/sp ace' --section \"<heading>\"\n"
	if got := navText(t, root, "toc", "b/sp ace"); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
