package tagwrite_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/okferr"
)

const registerOnlyConfig = "[register]\nscope = \"hull\"\nfile = \".glossary/hull.jsonl\"\n"

// A hull bundle declares its glossary register in its own `.okf.toml`; that file alone does not make
// the root a catalogue, so `migrate --mount` plans the bundle as it does without the file.
func TestMigrateMountAcceptsRegisterOnlyConfig(t *testing.T) {
	cat := catalogueWith(t, "", nil)
	if err := os.MkdirAll(filepath.Join(cat, "own"), 0o755); err != nil {
		t.Fatal(err)
	}
	hull := hullRoot(t)
	plain := migrate(t, hull, "--mount", filepath.Join(cat, "own"))
	writeAll(t, hull, map[string]string{".okf.toml": registerOnlyConfig})
	got := migrate(t, hull, "--mount", filepath.Join(cat, "own"))
	if len(got.Files) == 0 || len(got.Files) != len(plain.Files) {
		t.Errorf("register-only hull plans %d files, the bundle without the file %d: %+v vs %+v", len(got.Files), len(plain.Files), got.Files, plain.Files)
	}
}

// A root with an index.md with frontmatter that holds bundles stays a catalogue and stays refused:
// whatever else its config carries, a register is no proof of a single bundle.
func TestMigrateMountRefusesCatalogueSource(t *testing.T) {
	cat := catalogueWith(t, "", nil)
	if err := os.MkdirAll(filepath.Join(cat, "own"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		config string
		files  map[string]string
	}{
		"empty config":            {"", nil},
		"copies only":             {"[register.copies]\nx = \"p/x.jsonl\"\n", nil},
		"register plus copies":    {registerOnlyConfig + "\n[register.copies]\nx = \"p/x.jsonl\"\n", nil},
		"register plus published": {registerOnlyConfig + "\n[published]\nown = \"/src/own\"\n", nil},
		"register plus TYPES.md":  {registerOnlyConfig, map[string]string{"TYPES.md": "x\n"}},
		"register plus SPEC.md":   {registerOnlyConfig, map[string]string{"SPEC.md": "x\n"}},
	} {
		src := hullRoot(t)
		writeAll(t, src, c.files)
		writeAll(t, src, map[string]string{".okf.toml": c.config})
		_, err := runErr(t, src, "migrate", "--mount", filepath.Join(cat, "own"))
		if e := okferr.As(err); e == nil || e.Kind != okferr.InvalidInput || !strings.Contains(err.Error(), "not a catalogue") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
