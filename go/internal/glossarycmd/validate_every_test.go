package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// seedRoot writes the files below a new temp dir and returns it; the user config is empty.
func seedRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const demoToml = "[register]\nscope = \"demo\"\nfile = \"b/register.jsonl\"\n"

// schemaOnly is a root with a register of no records and the given extension file.
func schemaOnly(t *testing.T, extension string) string {
	return seedRoot(t, map[string]string{".okf.toml": demoToml, "b/register.jsonl": "", "b/register.schema.toml": extension})
}

// TestValidateEveryFinding is the golden of each check with every finding the check can report, so
// the wording of each message and its fix line is read in one place.
func TestValidateEveryFinding(t *testing.T) {
	t.Run("schema", func(t *testing.T) {
		var out strings.Builder
		for _, ext := range []string{
			// every fault of a field and of the references
			`[term.fields]
status = { type = "string" }
form = { type = "string" }
Bad-Name = { type = "string" }
notable = 3
empty = {}
colour = { type = "string", hue = 1 }
quoted = { type = 3 }
flagged = { type = "string", required = "yes" }
listed = { type = "choice", values = "x" }
sentences = { type = "text", max_sentences = 0 }
unknowntype = { type = "nope" }
choice = { type = "choice" }
see = { type = "pointer" }
see2 = { type = "pointers", target_kind = ["widget"], scope = "moon" }
stray = { type = "string", target_kind = ["term"], scope = "register" }
kinds = { type = "enum", enum_from = "x", enum_depth = "deep", enum_status = ["nonsense"] }
sys = { type = "string", system = true }
idtype = { type = "id" }
[references]
types = ["code", "a", "a", "Bad"]
typez = 1
`,
			// every fault of a table
			"term = 3\n[collection]\nfields = 1\nextra = 2\n[widget.fields]\nx = { type = \"string\" }\n[references]\ntypez = 1\n",
			"term = {}\n",
			"[term.fields]\nx = {\n",
		} {
			out.WriteString(run(t, schemaOnly(t, ext), "validate", "schema") + "\n")
		}
		out.WriteString(run(t, rootCopy(t, "root-validate-warn"), "validate", "schema"))
		golden(t, "validate-schema-every-finding", out.String())
	})

	t.Run("data", func(t *testing.T) {
		const extension = `[term.fields]
owner = { type = "string" }
flag = { type = "bool" }
tags = { type = "strings" }
level = { type = "choice", values = ["a", "b"] }
see = { type = "pointer", scope = "register", target_kind = ["term"] }
part = { type = "enum", enum_from = "demo.trm.kinds#0a10" }
[collection.fields]
req = { type = "string", required = true }
`
		const register = `{"id":"0A07","handle":"demo.trm.upper","kind":"term","name":"Upper","summary":"U.","status":"draft"}
{"id":"0a01","handle":"demo.trm.root","kind":"term","name":"Root","summary":"One. Two. Three. Four.","status":"approved","colour":"red","flag":"yes","tags":"x","level":"c","see":"0b01","owner":5,"part":"demo.trm.kinds#0a10","parents":["0a09"],"references":[{"type":"bogus","target":"docs/missing.md"},{"type":"documentation"},{"type":"documentation","target":"../outside.md"}]}
{"id":"0a02","handle":"demo.trm.child","kind":"term","name":"Child","summary":"C.","status":"approved","parents":["0a03"]}
{"id":"0a03","handle":"demo.trm.parent","kind":"term","name":"Parent","summary":"P.","status":"draft","parents":["0a02"]}
{"id":"0a04","handle":"demo.trm.dup","kind":"term","name":"Dup","summary":"D.","status":"deprecated"}
{"id":"0a04","handle":"demo.trm.dup-two","kind":"term","name":"Dup Two","summary":"D.","status":"draft"}
{"id":"0a05","handle":"demo.trm.bare","kind":"term","name":"Bare","status":"draft"}
{"id":"0a06","handle":"demo.trm.twin","kind":"term","name":"Twin","summary":"T.","status":"draft","avoid":["Bare"]}
{"id":"0a07","handle":"demo.trm.unreachable","kind":"term","name":"Unreachable","summary":"U.","status":"draft","see":"0a05","sees":"0a09"}
{"id":"0a10","handle":"demo.trm.kinds","kind":"term","name":"Kinds","summary":"K.","status":"draft"}
{"id":"0b01","handle":"demo.col.set","kind":"collection","name":"Set","summary":"S.","status":"draft","form":"grid","members":["0a09","0c02","0a05"]}
{"id":"0c01","kind":"removed"}
{"id":"0c01","handle":"demo.trm.back","kind":"term","name":"Back","summary":"B.","status":"draft"}
{"id":"0c02","kind":"removed"}
{"id":"0c03","kind":"removed","name":"Old"}
`
		var out strings.Builder
		out.WriteString(run(t, seedRoot(t, map[string]string{".okf.toml": demoToml, "b/register.jsonl": register, "b/register.schema.toml": extension}), "validate", "data") + "\n")
		dep, _ := renamedHost(t) // the origin renamed a term: the pointers to it are stale
		out.WriteString(run(t, dep, "validate", "data") + "\n")
		a := crossHost(t, `{"id": "0001", "handle": "a.trm.top", "kind": "term", "name": "Top", "summary": "The top.", "status": "approved", "parents": ["0a0a"]}`+"\n"+midRef, crossBelow, "")
		out.WriteString(run(t, a, "validate", "data") + "\n")
		unopened := crossHost(t, `{"id": "0001", "handle": "a.trm.x", "kind": "term", "name": "X", "summary": "S.", "status": "draft"}`+"\n", "", ", 7")
		out.WriteString(run(t, unopened, "validate", "data") + "\n")
		out.WriteString(run(t, enumHost(t, "softarch.trm.draft-child#4c04"), "validate", "data"))
		golden(t, "validate-data-every-finding", out.String())
	})

	t.Run("docs", func(t *testing.T) {
		root := rootCopy(t, "root-validate-docs")
		extra := map[string]string{
			"docs/damaged.md":   "# Damaged\n\n<!-- /okf:glossary -->\n\n<!-- okf:glossary -->\n\n<!-- /okf:glossary extra -->\n\n<!-- okf:glossary demo.col.nothing -->\n",
			"docs/ambiguous.md": "# Ambiguous\n\n<!-- okf:glossary demo.col.twin -->\n<!-- /okf:glossary -->\n",
			"docs/term.md":      "# Term\n\n<!-- okf:glossary demo.trm.gate -->\n<!-- /okf:glossary -->\n",
		}
		for name, text := range extra {
			if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		register, err := os.OpenFile(filepath.Join(root, "b", "register.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer register.Close()
		if _, err := register.WriteString(`{"id": "1c06", "kind": "collection", "name": "Twin", "summary": "T.", "members": [], "form": "list"}
{"id": "1c07", "kind": "collection", "name": "Twin", "summary": "T.", "members": [], "form": "list"}
`); err != nil {
			t.Fatal(err)
		}
		golden(t, "validate-docs-every-finding", run(t, root, "validate", "docs"))
	})
}

// TestValidateDocsSkipsNestedCatalogue: a subdirectory with its own .okf.toml is another catalogue;
// its broken block is no finding, a broken block of the root's own documents still is.
func TestValidateDocsSkipsNestedCatalogue(t *testing.T) {
	root := rootCopy(t, "root-validate-docs")
	broken := "# Broken\n\n<!-- okf:glossary demo.col.nowhere -->\n<!-- /okf:glossary -->\n"
	for name, text := range map[string]string{"nested/.okf.toml": "", "nested/doc.md": broken} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out := run(t, root, "validate", "docs"); strings.Contains(out, "nested/doc.md") {
		t.Fatalf("nested catalogue checked:\n%s", out)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "own.md"), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := run(t, root, "validate", "docs"); !strings.Contains(out, "docs/own.md") {
		t.Fatalf("own broken block not reported:\n%s", out)
	}
}
