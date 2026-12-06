package evalfixture

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func catalogueRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, b := range []string{CorrectBundle, WrongBundle, "other"} {
		if err := os.MkdirAll(filepath.Join(root, b), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestSeedWritesFourFixturesAndTeardownIsIdempotent(t *testing.T) {
	root := catalogueRoot(t)
	paths, err := Seed(root)
	if err != nil || len(paths) != 4 {
		t.Fatalf("Seed = %v, %v; want four paths", paths, err)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("fixture missing: %v", err)
		}
	}
	// A second seed leaves exactly the same four files.
	again, err := Seed(root)
	if err != nil || !slices.Equal(again, paths) {
		t.Fatalf("second Seed = %v, %v; want %v", again, err, paths)
	}
	removed, err := Teardown(root)
	if err != nil || len(removed) != 4 {
		t.Fatalf("Teardown = %v, %v; want four removals", removed, err)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s survived Teardown", p)
		}
	}
	if removed, err := Teardown(root); err != nil || len(removed) != 0 {
		t.Errorf("second Teardown = %v, %v; want nothing", removed, err)
	}
}

func TestTeardownKeepsForeignFiles(t *testing.T) {
	root := catalogueRoot(t)
	keep := filepath.Join(root, "other", "note.md")
	strayOutside := filepath.Join(root, "other", Prefix+"x.md")
	hidden := filepath.Join(root, CorrectBundle, ".git", Prefix+"x.md")
	for _, p := range []string{keep, hidden} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(strayOutside, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Teardown(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("foreign file removed: %v", err)
	}
	if _, err := os.Stat(hidden); err != nil {
		t.Errorf("file in a hidden directory removed: %v", err)
	}
	if _, err := os.Stat(strayOutside); !os.IsNotExist(err) {
		t.Errorf("prefixed file in another bundle survived")
	}
}

func TestSeedCreatesMissingBundlesButRefusesASymlink(t *testing.T) {
	root := t.TempDir()
	if paths, err := Seed(root); err != nil || len(paths) != 4 {
		t.Fatalf("Seed on an empty root = %v, %v; want four paths", paths, err)
	}
	linked := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(linked, CorrectBundle)); err != nil {
		t.Fatal(err)
	}
	if _, err := Seed(linked); err == nil {
		t.Fatal("Seed into a symlinked bundle succeeded")
	}
}
