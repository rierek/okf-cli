package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// blockRegister: Gate > Door (draft) > Latch, Bolt alone; Entrances holds Gate, Everything holds
// Entrances, Latch again and Bolt (Latch must show once).
const blockRegister = `{"id": "0a01", "kind": "term", "name": "Gate", "aliases": [{"name": "Tor", "lang": "de"}], "summary": "A checkpoint.", "status": "approved"}
{"id": "0a02", "kind": "term", "name": "Door", "summary": "An opening.", "status": "draft", "parents": ["0a01"]}
{"id": "0a03", "kind": "term", "name": "Latch", "summary": "A fastener.", "status": "approved", "parents": ["0a02"]}
{"id": "0a04", "kind": "term", "name": "Bolt", "summary": "A pin.", "status": "approved"}
{"id": "1c01", "kind": "collection", "name": "Entrances", "summary": "E.", "members": ["0a01"], "form": "list", "names_lang": "de"}
{"id": "1c02", "kind": "collection", "name": "Everything", "summary": "E.", "members": ["1c01", "0a03", "0a04"], "form": "list"}
`

const (
	openEntrances = "<!-- okf:glossary demo.col.entrances -->\n"
	closeBlock    = "<!-- /okf:glossary -->\n"
)

// blockRoot is a root with the register above and the documents given, paths relative to the root.
func blockRoot(t *testing.T, docs map[string]string) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // the dependent check reads the user config: never the real one
	root := t.TempDir()
	files := map[string]string{
		".okf.toml":        "[register]\nscope = \"demo\"\nfile = \"b/register.jsonl\"\n",
		"b/register.jsonl": blockRegister,
	}
	for name, text := range docs {
		files[name] = text
	}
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

func readFile(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// stdoutOf is the stdout part of a run record.
func stdoutOf(record string) string {
	_, out, _ := strings.Cut(record, "--- stdout\n")
	out, _, _ = strings.Cut(out, "--- stderr\n")
	return out
}

// blockContent is the text between the first marker pair of a document.
func blockContent(t *testing.T, doc string) string {
	t.Helper()
	_, rest, ok := strings.Cut(doc, " -->\n")
	content, _, closed := strings.Cut(rest, closeBlock)
	if !ok || !closed {
		t.Fatalf("no block in %q", doc)
	}
	return content
}

func TestInsertRenderUpdateAgree(t *testing.T) {
	const guide = "# Guide\n\nRunning text.\n"
	root := blockRoot(t, map[string]string{"docs/guide.md": guide})

	rendered := stdoutOf(run(t, root, "render", "demo.col.entrances"))
	want := "- **Door** — An opening.\n- **Latch** — A fastener.\n- **Tor** — A checkpoint.\n"
	if rendered != want {
		t.Fatalf("render:\n%s\nwant:\n%s", rendered, want)
	}

	if out := run(t, root, "insert", "docs/guide.md", "Entrances"); !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "docs/guide.md:5  demo.col.entrances  inserted\n") {
		t.Fatalf("insert: %s", out)
	}
	doc := readFile(t, root, "docs/guide.md")
	if doc != guide+"\n"+openEntrances+want+closeBlock {
		t.Errorf("only lines are added after the running text:\n%s", doc)
	}
	// a second insert with another collection adds a second block; the running text has no marker
	run(t, root, "insert", "docs/guide.md", "demo.col.everything")
	doc2 := readFile(t, root, "docs/guide.md")
	if before, _, _ := strings.Cut(doc2, "<!-- okf:glossary"); !strings.HasPrefix(doc2, doc) || strings.Count(doc2, "<!-- okf:glossary demo.col.") != 2 || before != guide+"\n" {
		t.Errorf("two blocks:\n%s", doc2)
	}

	// update after the register changed: the block follows, byte-equal to render
	reg := strings.Replace(blockRegister, `An opening.`, `An opening, changed.`, 1)
	if err := os.WriteFile(filepath.Join(root, "b/register.jsonl"), []byte(reg), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := run(t, root, "update"); !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "docs/guide.md:5  demo.col.entrances  updated\n") {
		t.Fatalf("update: %s", out)
	}
	if got, want := blockContent(t, readFile(t, root, "docs/guide.md")), stdoutOf(run(t, root, "render", "demo.col.entrances")); got != want {
		t.Errorf("the block is not what render prints:\n%s\nvs\n%s", got, want)
	}

	// form changes to table: the block becomes a table
	reg = strings.Replace(reg, `"form": "list", "names_lang": "de"`, `"form": "table", "names_lang": "de"`, 1)
	if err := os.WriteFile(filepath.Join(root, "b/register.jsonl"), []byte(reg), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "update")
	if content := blockContent(t, readFile(t, root, "docs/guide.md")); !strings.HasPrefix(content, "| Term | Summary | Status |\n| --- | --- | --- |\n") {
		t.Errorf("the block is no table:\n%s", content)
	}
}

func TestUpdateRegeneratesAllDocumentsOrOnlyTheGivenOnes(t *testing.T) {
	stale := "text\n" + openEntrances + "stale\n" + closeBlock + "after\n"
	root := blockRoot(t, map[string]string{"a.md": stale, "docs/b.md": stale, "docs/plain.md": "no block\n"})
	if out := run(t, root, "update", "docs/b.md"); !strings.Contains(out, "exit: 0\n") || strings.Contains(out, "a.md") {
		t.Fatalf("update docs/b.md: %s", out)
	}
	if readFile(t, root, "a.md") != stale || readFile(t, root, "docs/b.md") == stale {
		t.Error("only the given document is regenerated")
	}
	run(t, root, "update")
	if readFile(t, root, "a.md") != readFile(t, root, "docs/b.md") || readFile(t, root, "docs/plain.md") != "no block\n" {
		t.Error("without a document all documents with blocks are regenerated, the others stay")
	}
}

func TestUpdateWithAnUnresolvableMarkerExitsNonZeroAndRefreshesTheOthers(t *testing.T) {
	bad := "<!-- okf:glossary demo.col.nope -->\nstale\n" + closeBlock
	root := blockRoot(t, map[string]string{"x.md": bad + "mid\n" + openEntrances + "stale\n" + closeBlock})
	out := run(t, root, "update")
	if !strings.Contains(out, "exit: 2\n") || !strings.Contains(out, `the glossary block demo.col.nope names no collection of the register`) {
		t.Errorf("error and non-zero exit: %s", out)
	}
	doc := readFile(t, root, "x.md")
	if !strings.HasPrefix(doc, bad+"mid\n") || strings.Contains(blockContent(t, doc[len(bad)+4:]), "stale") {
		t.Errorf("the bad block stays, the next one is refreshed:\n%s", doc)
	}
}

func TestBlockVerbsPrintTheEnvelope(t *testing.T) {
	root := blockRoot(t, map[string]string{"g.md": "x\n"})
	render := envelopeOf(t, run(t, root, "render", "Entrances", "--json"))
	data, _ := render["data"].(map[string]any)
	if render["ok"] != true || data["handle"] != "demo.col.entrances" || !strings.HasPrefix(data["content"].(string), "- **Door**") {
		t.Errorf("render --json: %v", render)
	}
	insert := envelopeOf(t, run(t, root, "insert", "g.md", "Entrances", "--json"))
	if data, _ := insert["data"].(map[string]any); insert["ok"] != true || data["applied"] != true || len(data["files"].([]any)) != 1 {
		t.Errorf("insert --json: %v", insert)
	}
	update := envelopeOf(t, run(t, root, "update", "--json"))
	file := update["data"].(map[string]any)["files"].([]any)[0].(map[string]any)
	if applied := update["data"].(map[string]any)["applied"]; applied != false {
		t.Errorf("nothing was written, applied is %v", applied)
	}
	if update["ok"] != true || file["path"] != "g.md" || file["blocks"].([]any)[0].(map[string]any)["status"] != "unchanged" {
		t.Errorf("update --json: %v", update)
	}
	if err := os.WriteFile(filepath.Join(root, "g.md"), []byte("<!-- okf:glossary demo.col.nope -->\n"+closeBlock), 0o644); err != nil {
		t.Fatal(err)
	}
	failed := envelopeOf(t, run(t, root, "update", "--json"))
	if failed["ok"] != false || failed["data"] == nil {
		t.Errorf("a block left as it was is an error that carries the answer: %v", failed)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	stale := openEntrances + "stale\n" + closeBlock
	root := blockRoot(t, map[string]string{"a.md": stale, "b.md": "text\n"})
	for _, args := range [][]string{{"update", "--dry-run"}, {"insert", "b.md", "Entrances", "--dry-run"}} {
		out := run(t, root, args...)
		if !strings.Contains(out, "would be ") || !strings.Contains(out, "+++ b/") {
			t.Errorf("%v: %s", args, out)
		}
	}
	if readFile(t, root, "a.md") != stale || readFile(t, root, "b.md") != "text\n" {
		t.Error("a dry run changed a document")
	}
}

func TestInsertRefusesWhatItCannotFind(t *testing.T) {
	root := blockRoot(t, map[string]string{"g.md": "x\n", "notes.txt": "x\n", "fenced.md": "text\n```md\n"})
	for _, args := range [][]string{
		{"insert", "g.md", "Gate"}, // a term is no collection
		{"insert", "missing.md", "Entrances"},
		{"insert", "../g.md", "Entrances"},
		{"insert", "notes.txt", "Entrances"}, // only Markdown documents hold blocks
		{"insert", "fenced.md", "Entrances"}, // the document ends inside a fence: the block would not be one
	} {
		if out := run(t, root, args...); strings.Contains(out, "exit: 0\n") {
			t.Errorf("%v must fail: %s", args, out)
		}
	}
	if readFile(t, root, "g.md") != "x\n" || readFile(t, root, "fenced.md") != "text\n```md\n" || readFile(t, root, "notes.txt") != "x\n" {
		t.Error("a refused insert wrote")
	}
}
