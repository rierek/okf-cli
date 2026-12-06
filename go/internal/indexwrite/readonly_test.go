package indexwrite_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/commands"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/stdio"
)

var testApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	commands.Register(app)
	return app
})

func reindex(t *testing.T, root string, args ...string) error {
	t.Helper()
	_, err := reindexOut(t, root, args...)
	return err
}

// reindexOut is `okf reindex <args>` against the root: what it printed and its error.
func reindexOut(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"reindex"}, args...))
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

func TestReindexAboveBundlesLeavesReadOnlyOnesOut(t *testing.T) {
	root := catalogue(t, guarded)
	pubBefore, extBefore := stored(t, root, "pub/sub/index.md"), stored(t, root, "ext/sub/index.md")
	for _, target := range []string{".", "pub/.."} {
		out, err := reindexOut(t, root, target)
		if err != nil {
			t.Fatalf("reindex %s: %v", target, err)
		}
		if stored(t, root, "pub/sub/index.md") != pubBefore || stored(t, root, "ext/sub/index.md") != extBefore {
			t.Errorf("reindex %s wrote into a read-only bundle", target)
		}
		if !strings.Contains(stored(t, root, "own/sub/index.md"), "note") {
			t.Errorf("reindex %s left the local bundle alone", target)
		}
		for _, want := range []string{"read-only      pub  (published copy of /src/pub", "read-only      ext  (external bundle"} {
			if !strings.Contains(out, want) {
				t.Errorf("reindex %s: output lacks %q:\n%s", target, want, out)
			}
		}
		// reset the local bundle for the second target
		if err := os.WriteFile(filepath.Join(root, "own/sub/index.md"), []byte("---\ndescription: s\n---\n# Sub\n\n<!-- okf:index -->\n<!-- /okf:index -->\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// --init on the catalogue root creates no index in a read-only bundle either
	if _, err := reindexOut(t, root, "--init", "."); err != nil {
		t.Fatal(err)
	}
	if stored(t, root, "pub/sub/index.md") != pubBefore || stored(t, root, "ext/sub/index.md") != extBefore {
		t.Error("--init wrote into a read-only bundle")
	}
}

// An absolute target with a relative --root, and a link into a published bundle, are refused.
func TestReindexRefusesAbsoluteTargetAndLinks(t *testing.T) {
	root := catalogue(t, guarded)
	if err := os.Symlink("../pub", filepath.Join(root, "own", "lnk")); err != nil {
		t.Fatal(err)
	}
	before := stored(t, root, "pub/sub/index.md")
	t.Chdir(filepath.Dir(root))
	rel := filepath.Base(root)
	for _, tc := range []struct{ root, target string }{
		{rel, filepath.Join(root, "pub", "sub")},
		{rel, "own/lnk/sub"},
		{rel, "pub/sub"},
	} {
		err := reindex(t, tc.root, tc.target)
		if okferr.As(err).Code() != 2 || !strings.Contains(err.Error(), "okf --root /src/pub reindex sub`") {
			t.Errorf("reindex %s %s: %v", tc.root, tc.target, err)
		}
	}
	if stored(t, root, "pub/sub/index.md") != before {
		t.Error("the published bundle was written")
	}
}

// --check leaves read-only bundles out like the write run and counts them.
func TestReindexCheckLeavesReadOnlyOut(t *testing.T) {
	root := catalogue(t, guarded)
	out, err := reindexOut(t, root, "--check", ".")
	if err == nil {
		t.Log("nothing stale") // own is stale, so this is an error of class non-conformant
	}
	if strings.Contains(out, "pub/") || strings.Contains(out, "ext/") {
		t.Errorf("a read-only bundle is reported:\n%s", out)
	}
	for _, want := range []string{"stale   own/sub/index.md\nreindex: 1 stale, 0 uncovered, 1 without markers\nNext: okf reindex .\n", "read-only      pub  (published copy of /src/pub", "read-only      ext  (external bundle"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	// a target in a read-only bundle: nothing is checked, and nothing is reported clean
	out, err = reindexOut(t, root, "--check", "pub/sub")
	if err != nil || strings.Contains(out, "stale") || strings.Contains(out, "reindex:") ||
		!strings.Contains(out, "nothing checked: pub is read-only (published copy of /src/pub)") {
		t.Errorf("--check pub/sub: %v\n%s", err, out)
	}
}
