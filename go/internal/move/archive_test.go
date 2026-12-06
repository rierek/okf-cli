package move_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const generatedFM = "---\ntype: Note\ngenerated:\n  by: tool\n  at: 2026-01-01T00:00:00Z\ntags: [a, b]\n---\nBody.\n"

// stderrOf is what f writes to stderr (the text-mode notes).
func stderrOf(t *testing.T, f func()) string {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = file
	f()
	os.Stderr = saved
	file.Close()
	b, _ := os.ReadFile(file.Name())
	return string(b)
}

// archive writes `status: deprecated` into the archived file and keeps every other byte; the dry-run
// diff shows the change.
func TestArchiveDeprecatesConcept(t *testing.T) {
	root := tree(t, true, map[string]string{"cur/index.md": v03, "cur/a.md": generatedFM, "cur/x.md": fm})
	out, _, err := run(t, root, "archive", "cur/a")
	if err != nil || !strings.Contains(out, "+status: deprecated") {
		t.Fatalf("dry-run: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "_archive/cur/a.md")); err == nil {
		t.Fatal("dry-run moved the file")
	}
	if _, _, err := run(t, root, "archive", "cur/a", "--apply"); err != nil {
		t.Fatal(err)
	}
	got := read(t, root, "_archive/cur/a.md")
	if want := generatedFM; strings.Replace(got, "status: deprecated\n", "", 1) != want || !strings.Contains(got, "status: deprecated\n") {
		t.Errorf("archived file:\n%s", got)
	}
}

// A concept that is deprecated already keeps its frontmatter bytes.
func TestArchiveKeepsDeprecatedFrontmatter(t *testing.T) {
	text := "---\ntype: Note\nstatus:   \"deprecated\"   # retired\n---\nx\n"
	root := tree(t, true, map[string]string{"cur/index.md": v03, "cur/a.md": text})
	out, _, err := run(t, root, "archive", "cur/a", "--apply")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := read(t, root, "_archive/cur/a.md"); got != text {
		t.Errorf("archived file changed:\n%s", got)
	}
}

// Restore keeps the status and says so; rename never touches it.
func TestRestoreKeepsStatusAndNotesIt(t *testing.T) {
	root := tree(t, true, map[string]string{"cur/index.md": v03, "cur/a.md": generatedFM})
	if _, _, err := run(t, root, "archive", "cur/a", "--apply"); err != nil {
		t.Fatal(err)
	}
	var err error
	note := stderrOf(t, func() { _, _, err = run(t, root, "archive", "--restore", "_archive/cur/a", "--apply") })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "status: deprecated") {
		t.Errorf("no note naming the status: %q", note)
	}
	if got := read(t, root, "cur/a.md"); !strings.Contains(got, "status: deprecated\n") {
		t.Errorf("restore dropped the status:\n%s", got)
	}
	rename(t, root, "cur/a.md", "cur/b.md", "--apply")
	if got := read(t, root, "cur/b.md"); strings.Count(got, "status:") != 1 {
		t.Errorf("rename changed the status:\n%s", got)
	}
}

// A root that is one bundle archives a top-level concept and restores it.
func TestArchiveTopLevelInSingleBundle(t *testing.T) {
	root := tree(t, false, map[string]string{"index.md": v03, "top.md": fm + "x\n"})
	if out, _, err := run(t, root, "archive", "top", "--apply"); err != nil {
		t.Fatalf("archive: %v\n%s", err, out)
	}
	if got := read(t, root, "_archive/top.md"); !strings.Contains(got, "status: deprecated") {
		t.Errorf("archived:\n%s", got)
	}
	if out, _, err := run(t, root, "archive", "--restore", "_archive/top", "--apply"); err != nil {
		t.Fatalf("restore: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "top.md")); err != nil {
		t.Errorf("top.md not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "_archive/top.md")); err == nil {
		t.Error("archived copy left behind")
	}
}
