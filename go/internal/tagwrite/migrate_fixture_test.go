package tagwrite_test

import (
	"os/exec"
	"testing"
)

// migrateCatalogue is a temporary catalogue of files (path to text) with a `.okf.toml` that names
// config, for the migrate tests and the migrate steps that follow. With commitAs set, the files are
// committed to a fresh git repository by that author at a fixed time, so the history steps have a
// last body-changing commit to read.
func migrateCatalogue(t *testing.T, config string, files map[string]string, commitAs string) string {
	t.Helper()
	root := t.TempDir()
	writeAll(t, root, files)
	writeAll(t, root, map[string]string{".okf.toml": config})
	if commitAs == "" {
		return root
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-q", "-m", "fixture"}} {
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL="+commitAs,
			"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL="+commitAs,
			"GIT_AUTHOR_DATE=2026-06-01T10:00:00+00:00", "GIT_COMMITTER_DATE=2026-06-01T10:00:00+00:00")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}
