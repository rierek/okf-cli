package tagwrite_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// runErr is `okf <args>` against the root: stdout and the error of the handler.
func runErr(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	parsed, err := testApp().Parse(args)
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	_, err = parsed.Handler(root, parsed.Args)
	return out.String(), err
}

const fm = "---\ntype: Note\n---\n"

func writeAll(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// owner is a legacy (0.2) bundle whose canon block carries a relative link, a catalogue-absolute one,
// an anchor link and a URL; cons is a 0.3 bundle.
func syncCatalogue(t *testing.T, ownerPayload string) string {
	root := t.TempDir()
	writeAll(t, root, map[string]string{
		".okf.toml":           "",
		"own/index.md":        "---\nokf_version: \"0.2\"\n---\n",
		"own/target.md":       fm,
		"own/other.md":        fm,
		"own/owner.md":        fm + "\n<!-- okf:canon id=blk -->\n" + ownerPayload + "\n<!-- /okf:canon -->\n",
		"cons/index.md":       "---\nokf_version: \"0.3\"\n---\n",
		"cons/sub/c.md":       fm + "\nBody.\n",
		"cons/sub/other-c.md": fm + "\nBody.\n",
	})
	return root
}

const (
	relPayload    = "See [t](target.md) and [u](/own/other.md) and [s](target.md#sec) and [x](https://x.org/a)."
	legacyPayload = "See [t](/own/target.md) and [u](/own/other.md) and [s](/own/target.md#sec) and [x](https://x.org/a)."
)

func read1(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
