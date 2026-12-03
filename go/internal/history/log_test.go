package history_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/history"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@example.org", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	text := "---\ntype: Note\ngenerated: { by: human:erik, at: 2020-01-01T00:00:00Z }\n---\n" + body
	if err := os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, root, msg string) {
	t.Helper()
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", msg)
}

const prose = "A long enough body so that git sees a rename and not a delete plus an add.\nSecond line of the same text.\nThird line.\n"

// lastBody is the last commit that edited the body and left generated.at alone, as its commit message.
func lastBody(t *testing.T, root, rel string) string {
	t.Helper()
	c, err := history.New(root).LastBodyCommit(filepath.Join(root, rel), true)
	if err != nil {
		t.Fatal(err)
	}
	if c == nil {
		return ""
	}
	cmd := exec.Command("git", "log", "-1", "--format=%s", "--until="+c.Time.Format("2006-01-02T15:04:05Z07:00"))
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// D94: a commit that only rewrites link destinations is no body change; a text edit is, also next to
// a rewritten link; a rename with a link rewrite is none either.
func TestBodyChangeIgnoresLinkDestinations(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	write(t, root, "a.md", prose+"See [the page](/old/page.md \"Title\") and ![pic](assets/p.png).\n\n[ref]: /old/ref.md\n")
	commit(t, root, "add")
	if got := lastBody(t, root, "a.md"); got != "" {
		t.Fatalf("a regeneration counts as a body edit: %q", got)
	}

	write(t, root, "a.md", prose+"See [the page](page.md \"Title\") and ![pic](../assets/p.png).\n\n[ref]: ref.md\n")
	commit(t, root, "rewrite links")
	if got := lastBody(t, root, "a.md"); got != "" {
		t.Errorf("a pure link rewrite counts as a body change: %q", got)
	}

	git(t, root, "mv", "a.md", "b.md")
	write(t, root, "b.md", prose+"See [the page](../page.md \"Title\") and ![pic](../../assets/p.png).\n\n[ref]: ../ref.md\n")
	commit(t, root, "move with link rewrite")
	if got := lastBody(t, root, "b.md"); got != "" {
		t.Errorf("a rename with a link rewrite counts as a body change: %q", got)
	}

	write(t, root, "b.md", prose+"See [the other page](../page.md \"Title\") and ![pic](../../assets/p.png).\n\n[ref]: ../ref.md\n")
	commit(t, root, "edit link text")
	if got := lastBody(t, root, "b.md"); got == "" {
		t.Error("a change of the link text is no body change")
	}
}

// `[x](<a b.md>)` rewritten to `[x](a%20b.md)` changes no destination text: the brackets go with it.
func TestBodyChangeIgnoresAngleBracketDestinations(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	write(t, root, "a.md", prose+"See [the page](<old dir/a b.md>).\n")
	commit(t, root, "add")
	write(t, root, "a.md", prose+"See [the page](new/a%20b.md).\n")
	commit(t, root, "rewrite link")
	if got := lastBody(t, root, "a.md"); got != "" {
		t.Errorf("a rewrite from <dest> to an encoded dest counts as a body change: %q", got)
	}
}
