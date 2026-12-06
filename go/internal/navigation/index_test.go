package navigation_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
)

// index runs `okf index <args>` against the root and returns what it printed (JSON as one line).
func index(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"index"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	data, err := parsed.Handler(root, parsed.Args)
	if err != nil {
		t.Fatalf("index %v: %v", args, err)
	}
	if parsed.Args.JSON {
		raw, err := pyjson.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	return out.String()
}

// §8.1: index and prime read a bundle's title and description from the root frontmatter, else
// from the entry file's H1 and intro paragraph, else the title is the directory name.
func TestIndexAndPrimeReadBundleMetadata(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		".okf.toml":      "",
		"fm/index.md":    "---\ntitle: Fm Title\ndescription: From frontmatter.\n---\n# Heading\n\nIntro text.\n",
		"intro/index.md": "# Intro Heading\n\nIntro text.\n",
		"bare/index.md":  "---\nokf_version: \"0.3\"\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	text := index(t, root)
	for _, want := range []string{"fm      From frontmatter.\n", "intro   Intro text.\n", "\nbare\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("index lacks %q:\n%s", want, text)
		}
	}
	js := index(t, root, "--json")
	for _, want := range []string{
		`"bundle": "fm", "title": "Fm Title", "description": "From frontmatter."`,
		`"bundle": "intro", "title": "Intro Heading", "description": "Intro text."`,
		`"bundle": "bare", "title": "bare", "description": ""`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("index --json lacks %s:\n%s", want, js)
		}
	}
	if got := prime(t, root, "--full"); !strings.Contains(got, "description: From frontmatter.") {
		t.Errorf("prime lacks the frontmatter description:\n%s", got)
	}
}

// D80: a root without a catalogue marker whose index.md has frontmatter is one bundle; index and
// prime list that bundle once instead of its directories.
func TestIndexListsASingleBundleRootOnce(t *testing.T) {
	root := filepath.Join(t.TempDir(), "acme")
	for rel, text := range map[string]string{
		"index.md":         "---\nokf_version: \"0.3\"\ntitle: Acme Retail\ndescription: Finance for Acme.\n---\n",
		"tables/orders.md": "---\ntype: Table\n---\n",
		"metrics/gm.md":    "---\ntype: Metric\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := index(t, root), "Bundle  Description\nacme    Finance for Acme.\nindex: 1 bundle\nNext: okf index <bundle>\n"; got != want {
		t.Errorf("index = %q, want %q", got, want)
	}
	js := index(t, root, "--json")
	if want := `"bundles": [{"bundle": "acme", "title": "Acme Retail", "description": "Finance for Acme."}]`; !strings.Contains(js, want) {
		t.Errorf("index --json lacks %s:\n%s", want, js)
	}
	if got := prime(t, root, "--compact"); !strings.Contains(got, "acme (2 concepts)") || strings.Contains(got, "tables (") {
		t.Errorf("prime --compact does not list the root as one bundle:\n%s", got)
	}
}
