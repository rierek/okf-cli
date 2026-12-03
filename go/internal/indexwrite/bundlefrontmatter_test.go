package indexwrite_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// initRoot is a catalogue with a bundle b holding the given files (path relative to b).
func initRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files[".."+string(filepath.Separator)+".okf.toml"] = ""
	for rel, text := range files {
		p := filepath.Join(root, "b", rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func readIndex(t *testing.T, root, rel string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// stderrOf runs fn and returns what it wrote to os.Stderr (the notes of a call).
func stderrOf(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = w
	fn()
	os.Stderr = saved
	w.Close()
	out, _ := io.ReadAll(r)
	return string(out)
}

// §8.1: init gives a bundle-root index.md its metadata and never touches a subdirectory index.
func TestInitWritesBundleRootFrontmatter(t *testing.T) {
	t.Run("a created index starts with okf_version and title", func(t *testing.T) {
		root := initRoot(t, map[string]string{"a.md": "---\ntype: Note\n---\n"})
		if err := reindex(t, root, "b", "--init"); err != nil {
			t.Fatal(err)
		}
		got := readIndex(t, root, "b/index.md")
		if want := "---\nokf_version: \"0.3\"\ntitle: b\n---\n# b\n"; !strings.HasPrefix(got, want) {
			t.Errorf("index.md = %q, want prefix %q", got, want)
		}
	})

	t.Run("an index without frontmatter gets title and description, no version, and a note", func(t *testing.T) {
		root := initRoot(t, map[string]string{"index.md": "# Acme\n\nFinance for Acme.\n\nBody.\n"})
		notes := stderrOf(t, func() {
			if err := reindex(t, root, "b", "--init"); err != nil {
				t.Fatal(err)
			}
		})
		want := "---\ntitle: Acme\ndescription: Finance for Acme.\n---\n# Acme\n\nFinance for Acme.\n\nBody.\n"
		if got := readIndex(t, root, "b/index.md"); got != want {
			t.Errorf("index.md = %q, want %q", got, want)
		}
		if !strings.Contains(notes, "okf migrate") {
			t.Errorf("no migrate note: %q", notes)
		}
	})

	t.Run("an index with frontmatter keeps every key byte for byte", func(t *testing.T) {
		const fm = "---\nokf_version: \"0.3\"\nlicense:   MIT  # keep\ntitle: Mine\n---\n"
		root := initRoot(t, map[string]string{"index.md": fm + "# Acme\n\nFinance for Acme.\n"})
		notes := stderrOf(t, func() {
			if err := reindex(t, root, "b", "--init"); err != nil {
				t.Fatal(err)
			}
		})
		want := strings.TrimSuffix(fm, "---\n") + "description: Finance for Acme.\n---\n# Acme\n\nFinance for Acme.\n"
		if got := readIndex(t, root, "b/index.md"); got != want {
			t.Errorf("index.md = %q, want %q", got, want)
		}
		if strings.Contains(notes, "okf migrate") {
			t.Errorf("unexpected migrate note: %q", notes)
		}
	})

	t.Run("a body without H1 and intro adds nothing", func(t *testing.T) {
		root := initRoot(t, map[string]string{"index.md": "---\nokf_version: \"0.3\"\n---\nJust text.\n"})
		if err := reindex(t, root, "b", "--init"); err != nil {
			t.Fatal(err)
		}
		if got, want := readIndex(t, root, "b/index.md"), "---\nokf_version: \"0.3\"\n---\nJust text.\n"; got != want {
			t.Errorf("index.md = %q, want %q", got, want)
		}
	})

	t.Run("--check shows the frontmatter and writes nothing", func(t *testing.T) {
		const stored = "# Acme\n\nFinance for Acme.\n"
		root := initRoot(t, map[string]string{"index.md": stored})
		out, err := reindexOut(t, root, "b", "--init", "--check")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "+title: Acme") || !strings.Contains(out, "+description: Finance for Acme.") {
			t.Errorf("diff lacks the frontmatter:\n%s", out)
		}
		if got := readIndex(t, root, "b/index.md"); got != stored {
			t.Errorf("--check wrote: %q", got)
		}
	})

	t.Run("a subdirectory index and the catalogue root get none", func(t *testing.T) {
		const sub = "# Sub\n\nSub intro.\n"
		root := initRoot(t, map[string]string{"index.md": "---\nokf_version: \"0.3\"\n---\n", "sub/index.md": sub, "sub/a.md": "---\ntype: Note\n---\n"})
		if err := reindex(t, root, "b", "--init"); err != nil {
			t.Fatal(err)
		}
		if got := readIndex(t, root, "b/sub/index.md"); got != sub {
			t.Errorf("sub/index.md = %q, want %q", got, sub)
		}
		if err := reindex(t, root, ".", "--init"); err != nil {
			t.Fatal(err)
		}
		if got := readIndex(t, root, "index.md"); strings.HasPrefix(got, "---") {
			t.Errorf("the catalogue root index has frontmatter: %q", got)
		}
	})
}
