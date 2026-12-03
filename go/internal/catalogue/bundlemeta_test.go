package catalogue

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadBundleMeta(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  BundleMeta
	}{
		{"frontmatter wins", map[string]string{"index.md": "---\ntitle: Fm Title\ndescription: Fm desc.\n---\n# H1\n\nIntro.\n"},
			BundleMeta{Entry: "index.md", H1: "H1", Title: "Fm Title", Description: "Fm desc."}},
		{"H1 and intro without frontmatter keys", map[string]string{"index.md": "---\nokf_version: \"0.3\"\n---\n# H1\n\nIntro.\n"},
			BundleMeta{Entry: "index.md", H1: "H1", Title: "H1", Description: "Intro."}},
		{"no frontmatter", map[string]string{"index.md": "# H1\n\nIntro.\n"},
			BundleMeta{Entry: "index.md", H1: "H1", Title: "H1", Description: "Intro."}},
		{"empty frontmatter values fall back", map[string]string{"index.md": "---\ntitle: ''\ndescription: '  '\n---\n# H1\n\nIntro.\n"},
			BundleMeta{Entry: "index.md", H1: "H1", Title: "H1", Description: "Intro."}},
		{"directory name without title and H1", map[string]string{"index.md": "---\ndescription: D.\n---\n"},
			BundleMeta{Entry: "index.md", Title: "demo", Description: "D."}},
		{"INDEX-MAP.md is the entry, the frontmatter is that of index.md", map[string]string{"INDEX-MAP.md": "---\ntitle: Ignored\ndescription: Ignored.\n---\n# Map\n\nMap intro.\n", "index.md": "---\ntitle: T\n---\n"},
			BundleMeta{Entry: "INDEX-MAP.md", H1: "Map", Title: "T", Description: "Map intro."}},
		{"INDEX-MAP.md without index.md has no frontmatter source", map[string]string{"INDEX-MAP.md": "---\ntitle: Ignored\n---\n# Map\n\nMap intro.\n"},
			BundleMeta{Entry: "INDEX-MAP.md", H1: "Map", Title: "Map", Description: "Map intro."}},
		{"no entry file", map[string]string{"other.md": "x"}, BundleMeta{Title: "demo"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			bp := filepath.Join(t.TempDir(), "demo")
			if err := os.MkdirAll(bp, 0o755); err != nil {
				t.Fatal(err)
			}
			for fn, text := range c.files {
				if err := os.WriteFile(filepath.Join(bp, fn), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := ReadBundleMeta(bp, "demo")
			if err != nil || got != c.want {
				t.Errorf("ReadBundleMeta = %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
}
