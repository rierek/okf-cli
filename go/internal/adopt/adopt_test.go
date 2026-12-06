package adopt_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/adopt"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/stdio"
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
		"adopt: would move 2 files, rewrite 7 links\nNext: okf adopt --bundle shop --by agent/1 --move docs/runbook.md",
		"Runbook --move docs/with-fm.md docs/shop/operations/with-fm.md Note --apply\n",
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
	if !regexp.MustCompile(`\A---\ntype: Runbook\ntitle: Restart worker\ndescription: Restart the worker when stuck\.\ngenerated: \{by: agent/1, at: \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\}\n---\n\n# 1\. Restart worker`).MatchString(moved) {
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
		"README.md":          "[it](docs/shop/operations/restart-worker.md) (see docs/runbook.md)",
	} {
		if got := read(t, dir, rel); !strings.Contains(got, want) {
			t.Errorf("%s = %q, want it to contain %q", rel, got, want)
		}
	}
	// no link of the moved files and their neighbours uses the catalogue-rooted form
	for _, rel := range []string{"docs/shop/operations/restart-worker.md", "docs/guide.md", "docs/other/note.md"} {
		if regexp.MustCompile(`\]\(/`).MatchString(read(t, dir, rel)) {
			t.Errorf("%s holds a catalogue-rooted link", rel)
		}
	}
	for _, want := range []string{"frontmatter added: docs/shop/operations/restart-worker.md", "okf --root", "adopt: moved 2 files, rewrote 7 links", "README.md still mentions docs/runbook.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "crosslinks") {
		t.Errorf("adopt must run no crosslinks step:\n%s", out)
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

// A refused run leaves the tree exactly as it was: nothing moved, nothing written.
func refused(t *testing.T, dir, root string, wantInErr string, moves ...string) {
	t.Helper()
	before := sh(t, dir, "git", "status", "--porcelain")
	args := []string{"--bundle", "shop", "--by", "agent/1", "--apply"}
	for i := 0; i+2 < len(moves)+1 && i < len(moves); i += 3 {
		args = append(args, "--move", moves[i], moves[i+1], moves[i+2])
	}
	_, err := adoptCmd(t, root, args...)
	e, ok := err.(*okferr.Error)
	if !ok || e.Kind.Code() != 2 || !strings.Contains(err.Error(), wantInErr) {
		t.Fatalf("err = %v; want exit 2 containing %q", err, wantInErr)
	}
	if after := sh(t, dir, "git", "status", "--porcelain"); after != before {
		t.Errorf("a refused run changed files:\n%s", after)
	}
}

func TestSymlinkSourceIsRefusedAndItsTargetStaysUntouched(t *testing.T) {
	dir, root := repo(t)
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("# Secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "docs", "link.md")); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "git", "add", "docs/link.md")
	sh(t, dir, "git", "commit", "-q", "-m", "link")
	refused(t, dir, root, "not a regular file inside the repository", "docs/link.md", "docs/shop/operations/link.md", "Note")
	if got, _ := os.ReadFile(outside); string(got) != "# Secret\n" {
		t.Errorf("the link target was written: %q", got)
	}
	// a directory link that leaves the repository is refused too
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(dir, "docs", "linkdir")); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "git", "add", "docs/linkdir")
	sh(t, dir, "git", "commit", "-q", "-m", "linkdir")
	refused(t, dir, root, "not a regular file inside the repository", "docs/linkdir/secret.md", "docs/shop/operations/s.md", "Note")
}

func TestTargetOutsideTheBundleOrNotLocalOrNotMarkdownIsRefused(t *testing.T) {
	dir, root := repo(t)
	for name, tc := range map[string]struct{ new, mention string }{
		"dot dot inside": {"docs/shop/operations/../../other/x.md", "lies outside the bundle shop"},
		"dot dot escape": {"../escape.md", "paths must stay inside the repository"},
		"absolute":       {"/tmp/x.md", "paths must stay inside the repository"},
		"other bundle":   {"docs/other/x.md", "lies outside the bundle shop"},
		"catalogue root": {"docs/x.md", "lies outside the bundle shop"},
		"not markdown":   {"docs/shop/operations/x.txt", "must end in .md"},
	} {
		t.Run(name, func(t *testing.T) {
			refused(t, dir, root, tc.mention, "docs/runbook.md", tc.new, "Note")
		})
	}
	// the bundle name itself must stay inside the catalogue
	_, err := adoptCmd(t, root, "--bundle", "../other", "--by", "agent/1", "--move", "docs/runbook.md", "docs/shop/operations/x.md", "Note")
	if e, ok := err.(*okferr.Error); !ok || e.Kind.Code() != 2 {
		t.Errorf("--bundle ../other: err = %v; want exit 2", err)
	}
}

func TestFileNamedLikeAnOptionMoves(t *testing.T) {
	dir, root := repo(t)
	write(t, dir, "docs/-x.md", "# Dash\n\nA file whose name starts with a dash.\n")
	sh(t, dir, "git", "add", "-A")
	sh(t, dir, "git", "commit", "-q", "-m", "dash")
	if out, err := adoptCmd(t, root, "--bundle", "shop", "--by", "agent/1", "--apply",
		"--move", "docs/-x.md", "docs/shop/operations/-y.md", "Note"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(read(t, dir, "docs/shop/operations/-y.md"), "type: Note") {
		t.Error("the file was not moved and prepared")
	}
}

func TestDuplicateSourceIsRefused(t *testing.T) {
	dir, root := repo(t)
	refused(t, dir, root, "is moved twice",
		"docs/runbook.md", "docs/shop/operations/a.md", "Note", "docs/runbook.md", "docs/shop/operations/b.md", "Note")
}

func TestPublishedAndExternalBundlesAreNotWritten(t *testing.T) {
	dir, root := repo(t)
	write(t, dir, "docs/.okf.toml", "external = [\"other\"]\n[published]\nshop = \"/src/shop\"\n")
	sh(t, dir, "git", "add", "-A")
	sh(t, dir, "git", "commit", "-q", "-m", "guarded")
	// the target bundle is a published copy
	refused(t, dir, root, "refusing to write into shop", "docs/runbook.md", "docs/shop/operations/a.md", "Note")
	// a source in an external bundle cannot be moved out
	write(t, dir, "docs/.okf.toml", "[published]\nother = \"/src/other\"\n")
	sh(t, dir, "git", "add", "-A")
	sh(t, dir, "git", "commit", "-q", "-m", "guarded2")
	refused(t, dir, root, "refusing to write into other", "docs/other/note.md", "docs/shop/operations/n.md", "Note")
}

// A file in a published bundle that links to a moved file keeps its text; the run reports it.
func TestLinksInReadOnlyBundlesAreLeftAloneAndCounted(t *testing.T) {
	dir, root := repo(t)
	write(t, dir, ".placeholder", "")
	write(t, dir, "docs/.okf.toml", "[published]\nother = \"/src/other\"\n")
	sh(t, dir, "git", "add", "-A")
	sh(t, dir, "git", "commit", "-q", "-m", "published other")
	write(t, dir, "docs/other/plain.md", "plain docs/runbook.md\n")
	sh(t, dir, "git", "add", "-A")
	sh(t, dir, "git", "commit", "-q", "-m", "plain mention")
	before := read(t, dir, "docs/other/note.md")
	out, err := adoptCmd(t, root, append(moveArgs, "--apply")...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if read(t, dir, "docs/other/note.md") != before {
		t.Error("a file of a published bundle was rewritten")
	}
	if got := read(t, dir, "docs/other/plain.md"); got != "plain docs/runbook.md\n" {
		t.Errorf("a plain mention in a published bundle was rewritten: %q", got)
	}
	for _, want := range []string{
		"links: read-only      other  (published copy of /src/other",
		"mentions: read-only      other  (published copy of /src/other",
		"other/plain.md still mentions docs/runbook.md: published copy, change it at the source /src/other",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// A run that leaves the bundle below spec 0.3 ends with the Next step `okf migrate`.
func TestApplyEndsWithMigrateAdvice(t *testing.T) {
	dir, root := repo(t)
	write(t, dir, "docs/index.md", "---\nokf_version: \"0.2\"\n---\n")
	sh(t, dir, "git", "add", "-A")
	sh(t, dir, "git", "commit", "-q", "-m", "legacy root")
	out, err := adoptCmd(t, root, append([]string{"--apply"}, moveArgs...)...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out, "\nNext: okf migrate\n") {
		t.Errorf("output does not end with the migrate advice:\n%s", out)
	}
}
