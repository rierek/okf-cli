package glossarycmd_test

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/commands"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// update rewrites the golden files: go test ./internal/glossarycmd -update
var update = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

// testApp is the full command tree, built once: the completers register in a process-wide table.
var testApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	commands.Register(app)
	return app
})

// run is the command line `okf glossary <args>` against the root, as cmd/okf runs it: the record
// holds the exit code, stdout and stderr (notes, and the failure message that main prints).
func run(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"glossary"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	errFile, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer errFile.Close()
	stderr := os.Stderr
	os.Stderr = errFile
	defer func() { os.Stderr = stderr }()

	call := func() (any, error) { return parsed.Handler(root, parsed.Args) }
	code := 0
	if parsed.Args.JSON {
		code = envelope.Run(parsed.Args.Name(), call)
	} else if _, err := call(); err != nil {
		failure := okferr.As(err)
		if failure.Message != "" {
			fmt.Fprintln(os.Stderr, failure.Message)
		}
		code = failure.Code()
	}
	if _, err := errFile.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	errText, _ := io.ReadAll(errFile)
	return fmt.Sprintf("$ okf glossary %s\nexit: %d\n--- stdout\n%s--- stderr\n%s", strings.Join(args, " "), code, out.String(), errText)
}

// rootCopy is a writable copy of the fixture root testdata/<name>. The root named "root" gets the
// register of the core's fixture, the one register file both packages test against.
func rootCopy(t *testing.T, name string) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // the dependent check reads the user config: never the real one
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", name))); err != nil {
		t.Fatal(err)
	}
	if name == "root" {
		data, err := os.ReadFile(filepath.Join("..", "glossary", "testdata", "register.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "b", "register.jsonl"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".golden")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden missing, rewrite with -update: %v", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from %s (rewrite with -update).\n--- got ---\n%s\n--- want ---\n%s", name, path, got, want)
	}
}

func TestShowGoldens(t *testing.T) {
	for _, c := range []struct {
		name string
		root string
		args []string
	}{
		{"name", "root", []string{"show", "Root"}},
		{"alias-json", "root", []string{"show", "Wurzel", "--json"}},
		{"handle", "root", []string{"show", "demo.trm.okf-toml"}},
		{"id-pointer", "root", []string{"show", "demo.trm.stale-slug#3d04"}},
		{"language-neutral", "root", []string{"show", "Größe"}},
		{"language-neutral-json", "root", []string{"show", "Größe", "--json"}},
		{"avoid", "root", []string{"show", "base dir"}},
		{"avoid-json", "root", []string{"show", "base dir", "--json"}},
		{"several", "root", []string{"show", "Schablone"}},
		{"several-json", "root", []string{"show", "Schablone", "--json"}},
		{"removed", "root", []string{"show", "5f06"}},
		{"removed-json", "root", []string{"show", "5f06", "--json"}},
		{"collection", "root", []string{"show", "demo.col.configuration"}},
		{"collection-reference", "root", []string{"show", "AOS methodology"}},
		{"term-reference", "root", []string{"show", "2c03"}},
		{"markdown-only-term", "root", []string{"show", "Zork"}},
		{"markdown-only-term-json", "root", []string{"show", "Zork", "--json"}},
		{"no-register-file", "root-bare", []string{"show", "Zork"}},
		{"no-register-file-json", "root-bare", []string{"show", "Zork", "--json"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			golden(t, c.name, run(t, rootCopy(t, c.root), c.args...))
		})
	}
}

// The register alone decides: another Markdown glossary text changes no answer.
func TestShowIgnoresMarkdownChanges(t *testing.T) {
	root := rootCopy(t, "root")
	before := run(t, root, "show", "Root", "--json") + run(t, root, "show", "Zork")
	changed := "- **Root** — rewritten.\n- **Zork** — rewritten.\n- **Fresh** — new.\n"
	if err := os.WriteFile(filepath.Join(root, "b", "glossary.md"), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if after := run(t, root, "show", "Root", "--json") + run(t, root, "show", "Zork"); after != before {
		t.Errorf("answer changed with the Markdown glossary:\n%s\n---\n%s", before, after)
	}
}

func TestExportGoldens(t *testing.T) {
	out := filepath.Join(t.TempDir(), "register.md")
	for _, c := range []struct {
		name string
		root string
		args []string
	}{
		{"export", "root", []string{"export"}},
		{"export-json", "root", []string{"export", "--json"}},
		{"export-no-register-file", "root-bare", []string{"export"}},
		{"export-no-declaration", "root-undeclared", []string{"export"}},
		{"export-no-declaration-json", "root-undeclared", []string{"export", "--json"}},
		{"export-format", "root", []string{"export", "--format", "oag"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.name == "export-format" {
				if _, err := testApp().Parse(append([]string{"glossary"}, c.args...)); err == nil {
					t.Fatal("--format must be an unknown option")
				}
				return
			}
			golden(t, c.name, run(t, rootCopy(t, c.root), c.args...))
		})
	}
	// --out writes the same Markdown that stdout prints.
	root := rootCopy(t, "root")
	stdout := run(t, root, "export")
	got := run(t, root, "export", "--out", out)
	if !strings.Contains(got, "wrote "+out) {
		t.Errorf("--out says nothing about the file:\n%s", got)
	}
	file, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, string(file)) || !strings.HasPrefix(string(file), "# Register demo\n\n5 terms") {
		t.Errorf("file differs from stdout:\n%s", file)
	}
}

// R4: the piped answer and --json carry no escape sequence.
func TestPipedAndJSONAnswersCarryNoEscapeSequence(t *testing.T) {
	root := rootCopy(t, "root")
	for _, args := range [][]string{{"list"}, {"show", "Root"}, {"show", "Schablone"}, {"list", "--json"}, {"show", "Root", "--json"}} {
		if out := run(t, root, args...); strings.Contains(out, "\x1b") {
			t.Errorf("okf glossary %v carries an escape sequence:\n%q", args, out)
		}
	}
}

// A wide character fills two cells: the columns of the list and the keys of show align by display width.
func TestListAlignsWideCharacters(t *testing.T) {
	root := rootCopy(t, "root")
	file := filepath.Join(root, "b", "register.jsonl")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	line := `{"id": "00aa", "handle": "demo.trm.go", "kind": "term", "name": "日本語 Go", "summary": "A wide name.", "status": "approved"}` + "\n"
	if err := os.WriteFile(file, append([]byte(line), data...), 0o644); err != nil {
		t.Fatal(err)
	}
	golden(t, "list-wide", run(t, root, "list"))
}
