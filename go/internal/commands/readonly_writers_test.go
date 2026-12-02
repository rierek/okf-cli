package commands_test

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

// run is `okf <args>` against root: its stdout and the error of the handler.
func run(t *testing.T, root string, args ...string) (string, error) {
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

func mustRun(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := run(t, root, args...)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out
}

const (
	guardedConfig = "external = [\"ext\"]\n[published]\npub = \"/src/pub\"\n"
	note          = "---\ntype: Note\n---\n"
	owner         = note + "<!-- okf:canon id=k -->\nfirst\n<!-- /okf:canon -->\n"
	placeholder   = note + "Run <env>.<region> now.\n"
)

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fixture is a catalogue with a local bundle, a published copy and an external bundle, each
// holding a concept that every writer has something to do for.
func fixture(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, ".okf.toml", config)
	for _, bundle := range []string{"own", "pub", "ext"} {
		write(t, root, bundle+"/c.md", placeholder)
	}
	write(t, root, "own/owner.md", owner)
	return root
}

func refusal(t *testing.T, err error, bundle string) {
	t.Helper()
	var e *okferr.Error
	if err == nil || !asError(err, &e) || e.Kind.Code() != 2 || !strings.Contains(err.Error(), "refusing to write into "+bundle) {
		t.Fatalf("err = %v; want exit 2 \"refusing to write into %s\"", err, bundle)
	}
}

func asError(err error, target **okferr.Error) bool {
	e, ok := err.(*okferr.Error)
	*target = e
	return ok
}

func TestVerifyRefusesAConceptInAPublishedOrExternalBundle(t *testing.T) {
	root := fixture(t, guardedConfig)
	for _, bundle := range []string{"pub", "ext"} {
		_, err := run(t, root, "verify", bundle+"/c", "--by", "agent/1")
		refusal(t, err, bundle)
		if read(t, root, bundle+"/c.md") != placeholder {
			t.Errorf("%s/c.md was written", bundle)
		}
	}
	mustRun(t, root, "verify", "own/c", "--by", "agent/1")
	if !strings.Contains(read(t, root, "own/c.md"), "verified") {
		t.Error("a concept of the local bundle is not verified")
	}
}

func TestSyncInsertRefusesAConsumerInAPublishedOrExternalBundle(t *testing.T) {
	root := fixture(t, guardedConfig)
	for _, bundle := range []string{"pub", "ext"} {
		_, err := run(t, root, "sync-insert", "--apply", bundle+"/c", "own/owner", "k")
		refusal(t, err, bundle)
		if read(t, root, bundle+"/c.md") != placeholder {
			t.Errorf("%s/c.md was written", bundle)
		}
	}
	mustRun(t, root, "sync-insert", "--apply", "own/c", "own/owner", "k")
	if !strings.Contains(read(t, root, "own/c.md"), "okf:sync") {
		t.Error("the local consumer got no block")
	}
}

func TestSyncUpdateSkipsConsumersInPublishedAndExternalBundlesAndReportsThem(t *testing.T) {
	root := fixture(t, "") // unguarded: the consumers get their block
	for _, bundle := range []string{"own", "pub", "ext"} {
		mustRun(t, root, "sync-insert", "--apply", bundle+"/c", "own/owner", "k")
	}
	write(t, root, ".okf.toml", guardedConfig)
	write(t, root, "own/owner.md", strings.Replace(owner, "first", "second", 1))
	stale := read(t, root, "pub/c.md")
	out, err := run(t, root, "sync-update", "--apply")
	if err != nil {
		t.Fatalf("sync-update: %v\n%s", err, out)
	}
	if !strings.Contains(read(t, root, "own/c.md"), "second") {
		t.Error("the local consumer was not updated")
	}
	for _, bundle := range []string{"pub", "ext"} {
		if read(t, root, bundle+"/c.md") != stale {
			t.Errorf("%s/c.md was written", bundle)
		}
	}
	for _, want := range []string{"read-only      pub  (published copy of /src/pub", "read-only      ext  (external bundle", "1 file(s) skipped"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestFixXMLTagsRefusesAnExplicitTargetAndSkipsABroadScope(t *testing.T) {
	root := fixture(t, guardedConfig)
	for _, target := range []string{"pub", "ext", "pub/"} {
		_, err := run(t, root, "fix-xml-tags", target)
		refusal(t, err, strings.TrimSuffix(target, "/"))
	}
	// the dry run of a protected target writes nothing and refuses nothing
	if _, err := run(t, root, "fix-xml-tags", "pub", "--check"); err != nil {
		t.Errorf("--check on a published bundle: %v", err)
	}
	out := mustRun(t, root, "fix-xml-tags")
	if !strings.Contains(read(t, root, "own/c.md"), "`<env>.<region>`") {
		t.Error("the local bundle was not rewritten")
	}
	for _, bundle := range []string{"pub", "ext"} {
		if read(t, root, bundle+"/c.md") != placeholder {
			t.Errorf("%s/c.md was written", bundle)
		}
	}
	for _, want := range []string{"read-only      pub  (published copy of /src/pub", "read-only      ext  (external bundle"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}
