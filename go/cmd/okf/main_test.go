package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/stdio"
)

// okf runs the binary's run() against a root and returns its exit code and stdout.
func okf(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	code := run(append([]string{"--root", root}, args...))
	return code, out.String()
}

func asOfRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range map[string]string{
		".okf.toml":  "",
		"b/index.md": "---\ndescription: d\n---\n# B\n\nIntro.\n",
		"b/a.md":     "---\ntype: Note\nstale_after: '2026-06-01'\n---\nfindable body\n",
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

// --as-of pins the clock of every command: staleness in list and find, the `at` of verify.
func TestAsOfPinsTheClock(t *testing.T) {
	root := asOfRoot(t)
	for asOf, stale := range map[string]string{"2026-01-01": `"staleness": "fresh"`, "2026-07-01": `"staleness": "stale"`, "2026-06-01T00:00:00Z": `"staleness": "stale"`} {
		for _, args := range [][]string{{"list", "--where", "type = Note", "--json"}, {"find", "findable", "--json"}} {
			code, out := okf(t, root, append([]string{"--as-of", asOf}, args...)...)
			if code != 0 || !strings.Contains(out, stale) {
				t.Errorf("--as-of %s %v: exit %d, want %s in\n%s", asOf, args, code, stale, out)
			}
		}
	}
	if code, _ := okf(t, root, "--as-of", "2026-12-01", "verify", "--by", "human:x", "b/a"); code != 0 {
		t.Fatalf("verify exit %d", code)
	}
	written, _ := os.ReadFile(filepath.Join(root, "b", "a.md"))
	if !strings.Contains(string(written), "at: 2026-12-01T00:00:00Z") {
		t.Errorf("verify did not write the pinned instant:\n%s", written)
	}
}

// versionLine is the one line `okf --version` prints; the build version in it changes with a release.
var versionLine = regexp.MustCompile(`^okf-cli \S+ \(OKF spec 0\.3\)\n$`)

func TestVersionFlag(t *testing.T) {
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	if code := run([]string{"--version"}); code != 0 {
		t.Fatalf("--version exit %d, want 0", code)
	}
	if !versionLine.MatchString(out.String()) {
		t.Errorf("--version printed %q", out.String())
	}
}

// D80: the no-marker note names only the third reading of a root, a bundle without root
// frontmatter. A catalogue and a root whose index.md has frontmatter get none.
func TestNoMarkerNoteOnlyForAssumedBundle(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		note  bool
	}{
		{"catalogue", map[string]string{".okf.toml": "", "b/index.md": "---\ndescription: d\n---\n"}, false},
		{"bundle with frontmatter", map[string]string{"index.md": "---\ndescription: d\n---\n", "a.md": "---\ntype: Note\n---\nx\n"}, false},
		{"no frontmatter", map[string]string{"index.md": "# B\n", "a.md": "---\ntype: Note\n---\nx\n"}, true},
	} {
		root := t.TempDir()
		for rel, text := range tc.files {
			p := filepath.Join(root, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		code, out := okf(t, root, "list", "--where", "type = Note", "--json")
		if code != 0 {
			t.Fatalf("%s: exit %d\n%s", tc.name, code, out)
		}
		if got := strings.Contains(out, "carries no catalogue marker"); got != tc.note {
			t.Errorf("%s: note = %v, want %v\n%s", tc.name, got, tc.note, out)
		}
	}
}

// A bundle that declares okf_version wins over the configured root when no --root is given.
func TestDeclaredBundleInCwdWinsOverConfiguredRoot(t *testing.T) {
	bundle, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	other, cfg := t.TempDir(), t.TempDir()
	for p, text := range map[string]string{
		filepath.Join(bundle, "index.md"):        "---\nokf_version: \"0.3\"\n---\n",
		filepath.Join(bundle, "a.md"):            "---\ntype: Note\n---\nx\n",
		filepath.Join(cfg, "okf", "config.toml"): "root = \"" + other + "\"\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Chdir(bundle)
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	if code := run([]string{"list", "--where", "type = Note", "--json"}); code != 0 || !strings.Contains(out.String(), `"a"`) {
		t.Errorf("exit %d\n%s", code, out.String())
	}
}
