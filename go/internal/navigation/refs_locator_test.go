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

// refs runs `okf refs <args>` against the root and returns what it printed.
func refs(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"refs"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	data, err := parsed.Handler(root, parsed.Args)
	if err != nil {
		t.Fatalf("refs %v: %v", args, err)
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

func refsTree(t *testing.T, marker bool, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if marker {
		files[".okf.toml"] = ""
	}
	for rel, text := range files {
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

const (
	v02 = "---\nokf_version: \"0.2\"\n---\n"
	v03 = "---\nokf_version: \"0.3\"\n---\n"
)

// Spec §6 through the locator: legacy `/<bundle>/` links of 0.2 bundles, `/` from the bundle root in a
// 0.3 bundle, relative links across bundles, and the Markdown forms of AM #69.
func TestRefsResolvesPerSpec(t *testing.T) {
	root := refsTree(t, true, map[string]string{
		"old/index.md": v02,
		"old/a.md":     "# A\n",
		"old/q.md":     "[legacy](/old/a.md)\n",
		"cur/index.md": v03,
		"cur/x.md":     "# X\n",
		"cur/p.md": "[sib](../old/a.md) [root](/x.md) [angle](<x.md> \"T\") [titled](x.md \"T\") []( x.md )\n" +
			"[wrong](/cur/x.md) [out](../../docs/z.md)\n",
	})
	in := refs(t, root, "old/a.md", "--in")
	for _, want := range []string{"old/q.md /old/a.md", "cur/p.md ../old/a.md"} {
		if !strings.Contains(strings.Join(strings.Fields(in), " "), want) {
			t.Errorf("inbound of old/a.md lacks %q:\n%s", want, in)
		}
	}
	in = refs(t, root, "cur/x.md", "--in")
	if strings.Count(in, "cur/p.md  x.md") != 3 || !strings.Contains(in, "cur/p.md  /x.md") || strings.Contains(in, "/cur/x.md") {
		t.Errorf("inbound of cur/x.md:\n%s", in)
	}
	out := refs(t, root, "cur/p.md", "--out")
	if !strings.Contains(out, "../../docs/z.md") || !strings.Contains(out, "external") ||
		!strings.HasSuffix(strings.Split(out, "\n")[7], "external") {
		t.Errorf("outbound of cur/p.md:\n%s", out)
	}
}

// A root that is one bundle: `/` is the bundle root (the spec example acme_retail).
func TestRefsInSingleBundle(t *testing.T) {
	root := refsTree(t, false, map[string]string{
		"index.md":             v03,
		"metrics/gm.md":        "# GM\n",
		"metrics/gm-legacy.md": "[gm](./gm.md)\n",
		"policies/ms.md":       "[gm](/metrics/gm.md)\n",
	})
	in := refs(t, root, "metrics/gm.md", "--in")
	for _, want := range []string{"policies/ms.md /metrics/gm.md", "metrics/gm-legacy.md ./gm.md"} {
		if !strings.Contains(strings.Join(strings.Fields(in), " "), want) {
			t.Errorf("inbound lacks %q:\n%s", want, in)
		}
	}
}

// refs --out --json carries the `external` key of every outbound row.
func TestRefsOutboundJSONCarriesExternal(t *testing.T) {
	root := refsTree(t, true, map[string]string{
		"b/index.md": v03,
		"b/a.md":     "[x](x.md) [out](../../docs/z.md)\n",
		"b/x.md":     "# X\n",
	})
	js := refs(t, root, "b/a.md", "--out", "--json")
	if !strings.Contains(js, `"external": false`) || !strings.Contains(js, `"external": true`) {
		t.Errorf("outbound json:\n%s", js)
	}
}

// A path field is an edge of refs, labelled with its key path in text and JSON.
func TestRefsListsPathFieldEdges(t *testing.T) {
	const note = "---\ntype: Note\n"
	root := refsTree(t, true, map[string]string{
		"cur/index.md":   v03,
		"cur/old.md":     note + "superseded_by: /new.md\nsources:\n  - resource: data/t.csv\n---\n[b](new.md)\n",
		"cur/new.md":     note + "---\nx\n",
		"cur/data/t.csv": "a,b\n",
	})
	in := refs(t, root, "cur/new.md", "--in", "--json")
	for _, want := range []string{`{"source": "cur/old.md", "link": "new.md", "field": null}`, `{"source": "cur/old.md", "link": "/new.md", "field": "superseded_by"}`} {
		if !strings.Contains(in, want) {
			t.Errorf("inbound lacks %s:\n%s", want, in)
		}
	}
	out := refs(t, root, "cur/old.md", "--out", "--json")
	if want := `"field": "sources[0].resource"`; !strings.Contains(out, want) || !strings.Contains(out, `"field": "superseded_by"`) {
		t.Errorf("outbound lacks path fields:\n%s", out)
	}
	if text := refs(t, root, "cur/new.md", "--in"); !strings.Contains(strings.Join(strings.Fields(text), " "), "cur/old.md /new.md superseded_by") {
		t.Errorf("text lacks the label:\n%s", text)
	}
}
