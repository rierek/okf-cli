package adopt_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/adopt"
	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

func adoptCmd(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	app := cli.NewApp()
	adopt.Register(app)
	parsed, err := app.Parse(append([]string{"adopt"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	_, err = parsed.Handler(root, parsed.Args)
	return out.String(), err
}

func sh(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func write(t *testing.T, repo, rel, text string) {
	t.Helper()
	p := filepath.Join(repo, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, repo, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repo, rel))
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return string(b)
}

const (
	runbook = "# 1. Restart worker\n\nRestart the worker when stuck. Then check the queue.\n\n" +
		"See [note](other/note.md#top), [guide](guide.md) and [web](https://x.y/z) and [self](#frag) and [readme](../README.md).\n"
	withFM = "---\ntype: Note\ntitle: Kept\n---\nBody of [guide](guide.md).\n"
)

// repo is a git repository whose docs/ is the catalogue: bundles shop and other, three files to
// adopt, one file that links to a moved file and one outside the catalogue.
func repo(t *testing.T) (repoDir, root string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "docs/shop/index.md", "---\ntype: Index\n---\n")
	write(t, dir, "docs/shop/operations/index.md", "---\ntype: Index\n---\n")
	write(t, dir, "docs/other/index.md", "---\ntype: Index\n---\n")
	write(t, dir, "docs/other/note.md", "---\ntype: Note\n---\nSee [runbook](../runbook.md).\n")
	write(t, dir, "docs/runbook.md", runbook)
	write(t, dir, "docs/with-fm.md", withFM)
	write(t, dir, "docs/guide.md", "# Guide\n\nBack to [runbook](runbook.md#steps).\n")
	write(t, dir, "README.md", "Run [it](docs/runbook.md) (see docs/runbook.md).\n")
	sh(t, dir, "git", "init", "-q")
	sh(t, dir, "git", "add", "-A")
	sh(t, dir, "git", "commit", "-q", "-m", "init")
	return dir, filepath.Join(dir, "docs")
}

var moveArgs = []string{"--bundle", "shop", "--by", "agent/1",
	"--move", "docs/runbook.md", "docs/shop/operations/restart-worker.md", "Runbook",
	"--move", "docs/with-fm.md", "docs/shop/operations/with-fm.md", "Note"}

func TestPreviewPrintsThePlanAndLinksAndChangesNothing(t *testing.T) {
	dir, root := repo(t)
	out, err := adoptCmd(t, root, moveArgs...)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"docs/runbook.md -> docs/shop/operations/restart-worker.md (Runbook)",
		"docs/guide.md: ](runbook.md#steps) -> ](shop/operations/restart-worker.md#steps)",
		"docs/other/note.md: ](../runbook.md) -> ](../shop/operations/restart-worker.md)",
		"README.md: ](docs/runbook.md) -> ](docs/shop/operations/restart-worker.md)",
		"docs/runbook.md: ](other/note.md#top) -> ](../../other/note.md#top)",
		"Preview only",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if status := sh(t, dir, "git", "status", "--porcelain"); status != "" {
		t.Errorf("the preview changed files:\n%s", status)
	}
}

func TestApplyMovesRewritesLinksRelativeAndAddsFrontmatter(t *testing.T) {
	dir, root := repo(t)
	out, err := adoptCmd(t, root, append(moveArgs, "--apply")...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if status := sh(t, dir, "git", "status", "--porcelain"); !strings.Contains(status, "docs/runbook.md -> docs/shop/operations/restart-worker.md") {
		t.Errorf("the file was not moved with git mv:\n%s", status)
	}
	moved := read(t, dir, "docs/shop/operations/restart-worker.md")
	if !regexp.MustCompile(`\A---\ntype: Runbook\ntitle: "Restart worker"\ndescription: "Restart the worker when stuck\."\ngenerated: \{ by: agent/1, at: \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ \}\n---\n\n# 1\. Restart worker`).MatchString(moved) {
		t.Errorf("frontmatter of the moved file:\n%s", moved)
	}
	for _, want := range []string{"](../../other/note.md#top)", "](../../guide.md)", "](../../../README.md)", "](https://x.y/z)", "](#frag)"} {
		if !strings.Contains(moved, want) {
			t.Errorf("moved file lacks %s:\n%s", want, moved)
		}
	}
	if got := read(t, dir, "docs/shop/operations/with-fm.md"); !strings.HasPrefix(got, "---\ntype: Note\ntitle: Kept\n---\nBody of [guide](../../guide.md).") {
		t.Errorf("a file with frontmatter keeps it and only its links change:\n%s", got)
	}
	for rel, want := range map[string]string{
		"docs/guide.md":      "[runbook](shop/operations/restart-worker.md#steps)",
		"docs/other/note.md": "[runbook](../shop/operations/restart-worker.md)",
		"README.md":          "[it](docs/shop/operations/restart-worker.md) (see docs/shop/operations/restart-worker.md)",
	} {
		if got := read(t, dir, rel); !strings.Contains(got, want) {
			t.Errorf("%s = %q, want it to contain %q", rel, got, want)
		}
	}
	// no link of the moved files and their neighbours uses the catalogue-absolute form
	for _, rel := range []string{"docs/shop/operations/restart-worker.md", "docs/guide.md", "docs/other/note.md"} {
		if regexp.MustCompile(`\]\(/`).MatchString(read(t, dir, rel)) {
			t.Errorf("%s holds a catalogue-absolute link", rel)
		}
	}
	for _, want := range []string{"frontmatter added: docs/shop/operations/restart-worker.md", "okf --root", "no leftover mentions of old paths"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "fix-crosslinks") {
		t.Errorf("adopt must run no fix-crosslinks step:\n%s", out)
	}
}

func TestGuardsRefuseWithExit2NamingTheMoveBeforeAnyChange(t *testing.T) {
	dir, root := repo(t)
	write(t, dir, "docs/untracked.md", "# U\n")
	write(t, dir, "docs/shop/operations/taken.md", "x\n")
	sh(t, dir, "git", "add", "docs/shop/operations/taken.md")
	sh(t, dir, "git", "commit", "-q", "-m", "taken")
	write(t, dir, "docs/shop/noindex/placeholder.txt", "x\n")
	for name, tc := range map[string]struct {
		move    []string
		mention string
	}{
		"missing source":   {[]string{"docs/none.md", "docs/shop/operations/a.md", "Note"}, "docs/none.md does not exist"},
		"target exists":    {[]string{"docs/runbook.md", "docs/shop/operations/taken.md", "Note"}, "docs/shop/operations/taken.md exists already"},
		"no index.md":      {[]string{"docs/runbook.md", "docs/shop/noindex/a.md", "Note"}, "docs/shop/noindex/index.md is missing"},
		"untracked source": {[]string{"docs/untracked.md", "docs/shop/operations/u.md", "Note"}, "not tracked by git"},
	} {
		before := sh(t, dir, "git", "status", "--porcelain")
		// the valid first move must not happen when the second one is refused
		args := append([]string{"--bundle", "shop", "--by", "agent/1", "--apply",
			"--move", "docs/with-fm.md", "docs/shop/operations/with-fm.md", "Note", "--move"}, tc.move...)
		_, err := adoptCmd(t, root, args...)
		e, ok := err.(*okferr.Error)
		if !ok || e.Kind.Code() != 2 || !strings.Contains(err.Error(), tc.mention) || !strings.Contains(err.Error(), "move ") {
			t.Errorf("%s: err = %v; want exit 2 naming the move and %q", name, err, tc.mention)
		}
		if after := sh(t, dir, "git", "status", "--porcelain"); after != before {
			t.Errorf("%s: files changed before the refusal:\n%s", name, after)
		}
	}
}
