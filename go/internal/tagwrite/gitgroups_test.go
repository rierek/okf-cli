package tagwrite

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// gitGroups asks git once per repository root, but a nested repository and a symlink into another
// repository each start their own lookup: git refuses a path beyond a symbolic link, and a nested
// repository owns its files.
func TestGitGroupsNestedRepoAndSymlink(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "cat")
	other := filepath.Join(base, "other")
	for _, d := range []string{"plain", "nested", "sub"} {
		must(t, os.MkdirAll(filepath.Join(root, d, "deep"), 0o755))
	}
	must(t, os.MkdirAll(filepath.Join(other, "sub"), 0o755))
	for _, dir := range []string{root, filepath.Join(root, "nested"), other} {
		if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v\n%s", err, out)
		}
	}
	must(t, os.Symlink(filepath.Join(other, "sub"), filepath.Join(root, "lnk")))
	aps := []string{
		filepath.Join(root, "plain", "deep", "a.md"), filepath.Join(root, "nested", "deep", "b.md"),
		filepath.Join(root, "lnk", "c.md"),
	}
	repos, outside := gitGroups(root, aps)
	if len(outside) != 0 {
		t.Fatalf("outside %v", outside)
	}
	want := map[string]string{root: "plain/deep/a.md", filepath.Join(root, "nested"): "deep/b.md", other: "sub/c.md"}
	for top, rel := range want {
		if got := repos[top]; len(got) != 1 || got[0].rel != rel {
			t.Errorf("repo %s: %v, want %s", top, got, rel)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
