package catalogue_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rierek/okf-cli/go/internal/catalogue"
)

const (
	declared   = "---\nokf_version: \"0.3\"\n---\n"
	undeclared = "---\ntitle: x\n---\n"
)

// tree writes files (relative path to text) under a fresh physical temp dir and returns it.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A declared bundle above cwd beats the configured root; a catalogue marker still wins at any
// height; frontmatter without okf_version does not count.
func TestCatalogueRootWalk(t *testing.T) {
	for _, tc := range []struct {
		name   string
		files  map[string]string
		cwd    string // relative to the tree
		config bool
		want   string // relative to the tree; "@config" is the configured root
	}{
		{"declared bundle beats config", map[string]string{"b/index.md": declared, "b/sub/a.md": ""}, "b/sub", true, "b"},
		{"marker above a declared bundle wins", map[string]string{".okf.toml": "", "b/index.md": declared, "b/sub/a.md": ""},
			"b/sub", true, "."},
		{"no okf_version falls to config", map[string]string{"b/index.md": undeclared, "b/sub/a.md": ""}, "b/sub", true, "@config"},
		{"nothing found", map[string]string{"b/sub/a.md": ""}, "b/sub", false, ""},
		{"nearest declared bundle wins", map[string]string{"outer/index.md": declared, "outer/inner/index.md": declared,
			"outer/inner/x/a.md": ""}, "outer/inner/x", true, "outer/inner"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := tree(t, tc.files)
			cfgRoot := tree(t, nil)
			cfg := tree(t, nil)
			if tc.config {
				if err := os.MkdirAll(filepath.Join(cfg, "okf"), 0o755); err != nil {
					t.Fatal(err)
				}
				toml := "root = \"" + cfgRoot + "\"\n"
				if err := os.WriteFile(filepath.Join(cfg, "okf", "config.toml"), []byte(toml), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("XDG_CONFIG_HOME", cfg)
			t.Chdir(filepath.Join(dir, tc.cwd))
			want := ""
			switch tc.want {
			case "@config":
				want = cfgRoot
			case "":
			default:
				want = filepath.Join(dir, tc.want)
			}
			got, err := catalogue.CatalogueRoot("", false)
			if err != nil || got != want {
				t.Errorf("CatalogueRoot = %q, %v; want %q", got, err, want)
			}
		})
	}
}
