package diffs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func readString(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func onlyEntries(t *testing.T, dir string, want ...string) {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range es {
		got = append(got, e.Name())
	}
	if len(got) != len(want) {
		t.Fatalf("entries in %s = %v, want %v", dir, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entries in %s = %v, want %v", dir, got, want)
		}
	}
}

func TestWriteFileVerbatim(t *testing.T) {
	t.Run("existing file keeps its mode", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "a.md")
		if err := os.WriteFile(p, []byte("old"), 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, 0o640); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileVerbatim(p, "new\r\ntext"); err != nil {
			t.Fatal(err)
		}
		if got := readString(t, p); got != "new\r\ntext" {
			t.Fatalf("content = %q", got)
		}
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o640 {
			t.Fatalf("mode = %v, want 0640", fi.Mode().Perm())
		}
		onlyEntries(t, dir, "a.md")
	})

	t.Run("symlink stays a symlink", func(t *testing.T) {
		dir := t.TempDir()
		real := filepath.Join(dir, "real")
		if err := os.Mkdir(real, 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(real, "t.md")
		if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "link.md")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileVerbatim(link, "new"); err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("link is no longer a symlink: %v %v", fi, err)
		}
		if got := readString(t, target); got != "new" {
			t.Fatalf("target = %q", got)
		}
		onlyEntries(t, real, "t.md")
	})

	t.Run("new file is created", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "n.md")
		if err := WriteFileVerbatim(p, "fresh"); err != nil {
			t.Fatal(err)
		}
		if got := readString(t, p); got != "fresh" {
			t.Fatalf("content = %q", got)
		}
		onlyEntries(t, dir, "n.md")
	})

	t.Run("invalid UTF-8 leaves the file unchanged", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "a.md")
		if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileVerbatim(p, "bad \xff"); err == nil {
			t.Fatal("want error")
		}
		if got := readString(t, p); got != "old" {
			t.Fatalf("content = %q", got)
		}
		onlyEntries(t, dir, "a.md")
	})

	t.Run("directory is refused", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "d")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileVerbatim(sub, "x"); err == nil {
			t.Fatal("want error")
		}
		onlyEntries(t, dir, "d")
		onlyEntries(t, sub)
	})

	t.Run("failure leaves no temp file", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("directory permissions are not enforced")
		}
		dir := t.TempDir()
		p := filepath.Join(dir, "a.md")
		if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0o755)
		if err := WriteFileVerbatim(p, "new"); err == nil {
			t.Fatal("want error")
		}
		if got := readString(t, p); got != "old" {
			t.Fatalf("content = %q", got)
		}
		onlyEntries(t, dir, "a.md")
	})

	t.Run("read-only file is refused", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}
		dir := t.TempDir()
		p := filepath.Join(dir, "a.md")
		if err := os.WriteFile(p, []byte("old"), 0o444); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileVerbatim(p, "new"); err == nil {
			t.Fatal("want error")
		}
		if got := readString(t, p); got != "old" {
			t.Fatalf("content = %q", got)
		}
		onlyEntries(t, dir, "a.md")
	})

	t.Run("dangling symlink creates the target", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "t.md")
		link := filepath.Join(dir, "link.md")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileVerbatim(link, "made"); err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("link is no longer a symlink: %v %v", fi, err)
		}
		if got := readString(t, target); got != "made" {
			t.Fatalf("target = %q", got)
		}
	})

	t.Run("other-case path keeps the on-disk name", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "foo.md"), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		other := filepath.Join(dir, "Foo.md")
		if _, err := os.Stat(other); err != nil {
			t.Skip("case-sensitive file system")
		}
		if err := WriteFileVerbatim(other, "new"); err != nil {
			t.Fatal(err)
		}
		onlyEntries(t, dir, "foo.md")
		if got := readString(t, filepath.Join(dir, "foo.md")); got != "new" {
			t.Fatalf("content = %q", got)
		}
	})
}

func TestWritePlanInterruptedKeepsOldContent(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.md")
	if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := renameOver
	renameOver = func(string, string) error { return errors.New("interrupted") }
	t.Cleanup(func() { renameOver = orig })
	oldText, newText := "old", "new"
	err := WritePlan(dir, []PlanEntry{{Path: "a.md", Old: &oldText, New: &newText}})
	if err == nil {
		t.Fatal("want error")
	}
	if got := readString(t, p); got != "old" {
		t.Fatalf("content = %q", got)
	}
	onlyEntries(t, dir, "a.md")
}
