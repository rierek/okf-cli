package ctx_test

import (
	"bytes"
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

func ctxCmd(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"ctx"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	data, err := parsed.Handler(root, parsed.Args)
	if err != nil {
		t.Fatalf("ctx %v: %v", args, err)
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

func external(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range map[string]string{
		".okf.toml":   "external = [\"ext\"]\n",
		"own/a.md":    "# A\n",
		"own/b.md":    "[a](a.md)\n",
		"ext/page.md": "[a](../own/a.md) [x](../own/gone.md)\n",
		"_ctx/s.md": "---\ntype: Context\ndescription: d\n---\n\n# s\n\n| pos | mode | path | comment |\n|---|---|---|---|\n" +
			"| 1 | pflicht | [a](../own/a.md) | a |\n| 2 | pflicht | [page](../ext/page.md) | p |\n",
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

// ctx inbound does not list a file of an external bundle that links into the catalogue.
func TestCtxInboundSkipsExternalBundleLinks(t *testing.T) {
	out := ctxCmd(t, external(t), "inbound", "s", "--include-internal")
	if !strings.Contains(out, "own/b.md") || strings.Contains(out, "ext/page.md  (") {
		t.Errorf("inbound:\n%s", out)
	}
}

// ctx outbound marks a link out of an external bundle [external] and never looks it up.
func TestCtxOutboundMarksExternalLinks(t *testing.T) {
	root := external(t)
	out := ctxCmd(t, root, "outbound", "s", "--include-internal")
	if strings.Count(out, "[external]") != 2 || strings.Contains(out, "[missing]") {
		t.Errorf("outbound:\n%s", out)
	}
	js := ctxCmd(t, root, "outbound", "s", "--include-internal", "--json")
	if !strings.Contains(js, `"external": true`) || !strings.Contains(js, `"external": false`) && strings.Contains(js, `"exists": true`) {
		t.Errorf("outbound json:\n%s", js)
	}
}
