package navigation_test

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
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

var testApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	commands.Register(app)
	return app
})

// primeRoot is a root with one bundle; config is its .okf.toml (none when empty).
func primeRoot(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b", "index.md"), []byte("---\ndescription: d\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if config != "" {
		if err := os.WriteFile(filepath.Join(root, ".okf.toml"), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// prime runs `okf prime <args>` against the root and returns what it printed.
func prime(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"prime"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	data, err := parsed.Handler(root, parsed.Args)
	if err != nil {
		t.Fatalf("prime %v: %v", args, err)
	}
	if parsed.Args.JSON {
		raw, err := envelope.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	return out.String()
}

const registerConfig = "[register]\nscope = \"demo\"\nfile = \"b/register.jsonl\"\n"

// part is the text from the heading "## Project language" up to the next heading.
func part(text string) (string, bool) {
	_, rest, ok := strings.Cut(text, "## Project language\n")
	if !ok {
		return "", false
	}
	body, _, _ := strings.Cut(rest, "\n## ")
	return strings.TrimSpace(body), true
}

func TestPrimeProjectLanguagePart(t *testing.T) {
	root := primeRoot(t, registerConfig)
	for _, args := range [][]string{nil, {"--compact"}, {"--full"}} {
		body, ok := part(prime(t, root, args...))
		if !ok {
			t.Fatalf("prime %v: no part Project language", args)
		}
		for _, want := range []string{"`demo`", "`b/register.jsonl`", "`okf glossary show <name>`"} {
			if !strings.Contains(body, want) {
				t.Errorf("prime %v: part lacks %s:\n%s", args, want, body)
			}
		}
		if n := len(strings.Split(body, "\n")) + 2; n > 6 { // heading and blank line count
			t.Errorf("prime %v: part takes %d lines, want at most 6", args, n)
		}
	}
}

func TestPrimeNoPartWithoutRegister(t *testing.T) {
	for _, config := range []string{"", "bundle = \"b\"\n"} {
		if _, ok := part(prime(t, primeRoot(t, config))); ok {
			t.Errorf("config %q: part Project language printed for a root without register", config)
		}
		if strings.Contains(prime(t, primeRoot(t, config), "--json"), `"language"`) {
			t.Errorf("config %q: language in the envelope data of a root without register", config)
		}
	}
}

func TestPrimeJSONCarriesPart(t *testing.T) {
	var data struct {
		Language string `json:"language"`
		Bundles  []string
	}
	if err := json.Unmarshal([]byte(prime(t, primeRoot(t, registerConfig), "--json")), &data); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(data.Language, "## Project language\n") || !strings.Contains(data.Language, "scope `demo`") {
		t.Errorf("data.language = %q", data.Language)
	}
	if len(data.Bundles) != 1 {
		t.Errorf("data.bundles = %v, want the one bundle", data.Bundles)
	}
}

func TestPrimeTakesNoTopic(t *testing.T) {
	if _, err := testApp().Parse([]string{"prime", "glossary"}); err == nil {
		t.Error("prime glossary parsed; a topic argument must be an unknown argument")
	}
}
