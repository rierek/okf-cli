package tagwrite_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/commands"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

var testApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	commands.Register(app)
	return app
})

// run is `okf <args>` against the root: the JSON data when --json is among the args, else stdout.
func run(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(args)
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	data, err := parsed.Handler(root, parsed.Args)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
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

const concept = "---\ntype: Note\ntags:\n  - old\n---\nBody.\n"

func catalogue(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range map[string]string{
		".okf.toml": config, "own/a.md": concept, "own/b.md": concept, "pub/a.md": concept, "ext/a.md": concept,
	} {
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

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const guarded = "external = [\"ext\"]\n[published]\npub = \"/src/pub\"\n"

func TestTagVerbsSkipReadOnlyBundles(t *testing.T) {
	for _, args := range [][]string{
		{"merge-tags", "--apply", "old", "--into", "new"},
		{"remove-tags", "--apply", "old"},
	} {
		root := catalogue(t, guarded)
		out := run(t, root, args...)
		if read(t, root, "own/a.md") == concept || read(t, root, "own/b.md") == concept {
			t.Errorf("%v: the local bundle was not rewritten", args)
		}
		for _, rel := range []string{"pub/a.md", "ext/a.md"} {
			if read(t, root, rel) != concept {
				t.Errorf("%v: %s changed", args, rel)
			}
		}
		for _, want := range []string{"read-only      pub  (published copy of /src/pub", "1 file(s) skipped", "read-only      ext  (external bundle"} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: output lacks %q:\n%s", args, want, out)
			}
		}
	}
}

func TestTagVerbsReportReadOnlyInJSON(t *testing.T) {
	root := catalogue(t, guarded)
	var got struct {
		ReadOnly []struct {
			Bundle  string
			Skipped int
			Reason  string
		} `json:"read_only"`
	}
	if err := json.Unmarshal([]byte(run(t, root, "remove-tags", "--apply", "--json", "old")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.ReadOnly) != 2 || got.ReadOnly[0].Bundle != "ext" || got.ReadOnly[1].Bundle != "pub" ||
		got.ReadOnly[1].Skipped != 1 || got.ReadOnly[1].Reason != "published copy of /src/pub" {
		t.Errorf("read_only = %+v", got.ReadOnly)
	}
}

// Without a [published] table (a throwaway clone) the published bundle is written as before.
func TestTagVerbsWritePublishedWithoutTable(t *testing.T) {
	root := catalogue(t, "external = [\"ext\"]\n")
	run(t, root, "remove-tags", "--apply", "old")
	if read(t, root, "pub/a.md") == concept {
		t.Error("pub was not written")
	}
	if read(t, root, "ext/a.md") != concept {
		t.Error("ext changed")
	}
}
