package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// enumHost is a root whose register `ham` has the enumeration field part over the children of
// softarch.trm.aos#6b1b, with one value, and the origin register `softarch` (a child, a draft
// child) on the host. XDG_CONFIG_HOME points into the temp dir.
func enumHost(t *testing.T, value string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"config/okf/config.toml": "[registers]\nsoftarch = \"../../softarch.jsonl\"\n",
		"root/.okf.toml":         "[register]\nscope = \"ham\"\nfile = \"ham.jsonl\"\ninclude = [\"softarch\"]\n",
		"root/ham.schema.toml":   "[term.fields]\npart = { type = \"enum\", enum_from = \"softarch.trm.aos#6b1b\" }\n",
		"root/ham.jsonl": `{"id": "1b01", "handle": "ham.trm.thing", "kind": "term", "name": "Thing", "summary": "S.", "status": "approved", "part": "` + value + `"}
{"id": "2c02", "kind": "termref", "target": "softarch.trm.child#1c01", "reach": "term"}
`,
		"softarch.jsonl": `{"id": "6b1b", "kind": "term", "name": "AOS", "summary": "S.", "status": "approved"}
{"id": "1c01", "kind": "term", "name": "Child", "summary": "S.", "status": "approved", "parents": ["6b1b"]}
{"id": "4c04", "kind": "term", "name": "Draft Child", "summary": "S.", "status": "draft", "parents": ["6b1b"]}
`,
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	return filepath.Join(dir, "root")
}

func TestSetRefusesAForeignDraftEnumerationValue(t *testing.T) {
	root := enumHost(t, "softarch.trm.child#1c01")
	before := hamFile(t, root)
	got := run(t, root, "set", "Thing", "part=softarch.trm.draft-child#4c04")
	if !strings.Contains(got, "exit: 2\n") || !strings.Contains(got, "a foreign draft is no value") || hamFile(t, root) != before {
		t.Errorf("a foreign draft value exits non-zero and writes nothing: %s", got)
	}
}

func TestValidateDataReportsAnEnumerationValueThatIsAForeignDraft(t *testing.T) {
	got := run(t, enumHost(t, "softarch.trm.draft-child#4c04"), "validate", "data")
	if !strings.Contains(got, "exit: 4\n") || !strings.Contains(got, "error: term ham.trm.thing (ham.jsonl, line 1) has the field part, whose value is not allowed: the term softarch.trm.draft-child#4c04 is still a draft in register softarch") {
		t.Errorf("a register holding a foreign draft value fails validate data: %s", got)
	}
}

func hamFile(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "ham.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
