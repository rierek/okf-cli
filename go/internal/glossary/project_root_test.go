package glossary

import (
	"os"
	"path/filepath"
	"testing"
)

func declare(t *testing.T, dir, scope string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "[register]\nscope = \"" + scope + "\"\nfile = \"r.jsonl\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".okf.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProjectRoot(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	declare(t, proj, "ext")
	// A nearer project with another scope is skipped.
	declare(t, filepath.Join(proj, "sub"), "other")
	reg := &Register{Scope: "ext", Path: filepath.Join(proj, "sub", "deep", "r.jsonl")}
	if err := os.MkdirAll(filepath.Dir(reg.Path), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ProjectRoot(reg)
	if err != nil || got != proj {
		t.Fatalf("ProjectRoot = %q, %v; want %q", got, err, proj)
	}
	if _, err := ProjectRoot(&Register{Scope: "nope", Path: reg.Path}); err == nil {
		t.Fatal("no declaring project: want error")
	}
	if _, err := ProjectRoot(&Register{Scope: "ext"}); err == nil {
		t.Fatal("no path: want error")
	}
}

// A register read under a relative root keeps an absolute path, so ProjectRoot can climb above
// the working directory.
func TestSetAddStoresAbsolutePath(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, ".okf.toml"), []byte("[register.copies]\next = \"ext.jsonl\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "ext.jsonl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(base)
	set, err := OpenAll(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Others) != 1 || !filepath.IsAbs(set.Others[0].Path) {
		t.Fatalf("Others = %+v, want one register with an absolute path", set.Others)
	}
}
