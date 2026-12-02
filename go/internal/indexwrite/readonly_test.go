package indexwrite_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/commands"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

var testApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	commands.Register(app)
	return app
})

func reindex(t *testing.T, root string, args ...string) error {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"reindex"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	saved := stdio.Writer
	stdio.Writer = &bytes.Buffer{}
	defer func() { stdio.Writer = saved }()
	_, err = parsed.Handler(root, parsed.Args)
	return err
}

func catalogue(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	for _, b := range []string{"own", "pub", "ext"} {
		for rel, text := range map[string]string{
			"index.md":     "---\nokf_version: \"0.3\"\n---\n# " + b + "\n",
			"sub/note.md":  "---\ntype: Note\ntitle: Note\ndescription: d\n---\n",
			"sub/index.md": "---\ndescription: s\n---\n# Sub\n\n<!-- okf:index -->\n<!-- /okf:index -->\n",
		} {
			p := filepath.Join(root, b, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".okf.toml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func stored(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const guarded = "external = [\"ext\"]\n[published]\npub = \"/src/pub\"\n"

func TestReindexRefusesPublishedAndExternal(t *testing.T) {
	root := catalogue(t, guarded)
	before := stored(t, root, "pub/sub/index.md")
	err := reindex(t, root, "pub/sub")
	failure := okferr.As(err)
	if err == nil || failure.Code() != 2 || !strings.Contains(failure.Message, "/src/pub") ||
		!strings.Contains(failure.Message, "okf --root /src/pub reindex sub") {
		t.Errorf("published: %v", err)
	}
	if stored(t, root, "pub/sub/index.md") != before {
		t.Error("the published bundle was written")
	}
	err = reindex(t, root, "ext")
	if failure := okferr.As(err); err == nil || failure.Code() != 2 || !strings.Contains(failure.Message, "external") {
		t.Errorf("external: %v", err)
	}
	// a read-only run of a read-only bundle is fine
	if err := reindex(t, root, "--check", "pub"); err != nil && strings.Contains(err.Error(), "refusing") {
		t.Errorf("--check refused: %v", err)
	}
}

func TestReindexWritesLocalAndUnguardedBundles(t *testing.T) {
	root := catalogue(t, guarded)
	if err := reindex(t, root, "own/sub"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stored(t, root, "own/sub/index.md"), "note") {
		t.Error("the local index was not written")
	}
	clone := catalogue(t, "external = [\"ext\"]\n")
	if err := reindex(t, clone, "pub/sub"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stored(t, clone, "pub/sub/index.md"), "note") {
		t.Error("without [published] the bundle was not written")
	}
}
