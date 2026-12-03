package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// renameRegister: Capability (0a01) is pointed to by the extension fields of Module (0a02), once
// through a stale handle, and by a pointer of another scope that must stay; Gizmo holds the
// alias Widget and the avoid entry Thing; Entrances (1c01) is the collection of the documents.
const renameRegister = `{"id": "0a01", "handle": "demo.trm.capability", "kind": "term", "name": "Capability", "summary": "What a system can do.", "status": "approved"}
{"id": "0a02", "handle": "demo.trm.module", "kind": "term", "name": "Module", "aliases": [{"name": "Unit"}], "summary": "A part.", "status": "approved", "avoid": ["Component"], "needs": ["demo.trm.capability#0a01", "demo.trm.module#0a02", "other.trm.capability#0a01"], "owner": "demo.trm.old-slug#0a01"}
{"id": "0a03", "handle": "demo.trm.gizmo", "kind": "term", "name": "Gizmo", "aliases": [{"name": "Widget"}], "summary": "A device.", "status": "draft", "avoid": ["Thing"]}
{"id": "1c01", "handle": "demo.col.entrances", "kind": "collection", "name": "Entrances", "summary": "E.", "members": ["0a01"], "form": "list"}
{"id": "1c02", "handle": "demo.col.exits", "kind": "collection", "name": "Exits", "summary": "X.", "members": ["0a03"], "form": "list"}
{"id": "2c03", "kind": "termref", "target": "other.trm.capability#9dc1", "reach": "term"}
{"id": "3d04", "handle": "demo.col.aos", "kind": "colref", "name": "AOS", "target": "other.col.aos#d445"}
`

const renameExtension = `# the tiers are the children of demo.trm.capability#0a01
[term.fields]
needs = { type = "pointers", scope = "foreign", target_kind = ["term"] }
owner = { type = "pointer", scope = "foreign", target_kind = ["term"] }
tier  = { type = "enum", enum_from = "demo.trm.capability#0a01" }
`

const (
	foreignRegister = `{"id": "9f01", "kind": "termref", "target": "demo.trm.capability#0a01", "reach": "term"}` + "\n"
	guideDoc        = "# Guide\n\n<!-- okf:glossary demo.col.entrances -->\n- old content\n<!-- /okf:glossary -->\n\n" +
		"Example in a fence:\n\n```\n<!-- okf:glossary demo.col.entrances -->\n<!-- /okf:glossary -->\n```\n"
	otherDoc = "<!-- okf:glossary demo.col.exits -->\n<!-- /okf:glossary -->\n<!-- okf:glossary demo.col.entrances -->\r\n<!-- /okf:glossary -->\r\n"
	txtDoc   = "<!-- okf:glossary demo.col.entrances -->\n<!-- /okf:glossary -->\n"
)

func renameRoot(t *testing.T) string {
	t.Helper()
	root := blockRoot(t, map[string]string{
		"b/register.jsonl":        renameRegister,
		"b/register.schema.toml":  renameExtension,
		"docs/guide.md":           guideDoc,
		"docs/deep/other.md":      otherDoc,
		"docs/notes.txt":          txtDoc,
		"other/register.jsonl":    foreignRegister,
		"other/.okf.toml":         "[register]\nscope = \"other\"\nfile = \"register.jsonl\"\n",
		"docs/untouched-term.md":  "Capability stays demo.trm.capability#0a01 here.\n",
		"docs/untouched-block.md": "<!-- okf:glossary demo.col.exits -->\n<!-- /okf:glossary -->\n",
	})
	return root
}

func TestRenameTermRewritesPointersAndExtensionAndKeepsTheID(t *testing.T) {
	root := renameRoot(t)
	foreign := readFile(t, root, "other/register.jsonl")

	out := run(t, root, "rename", "demo.trm.capability", "Fähigkeit")
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "renamed demo.trm.capability to demo.trm.faehigkeit#0a01\n") ||
		!strings.Contains(out, "rewrote b/register.schema.toml") {
		t.Fatalf("rename prints what it did: %s", out)
	}
	register := readFile(t, root, "b/register.jsonl")
	lines := strings.SplitAfter(register, "\n")
	wantLines := strings.SplitAfter(renameRegister, "\n")
	if lines[0] != strings.Replace(strings.Replace(wantLines[0], `"demo.trm.capability"`, `"demo.trm.faehigkeit"`, 1), `"Capability"`, `"Fähigkeit"`, 1) {
		t.Errorf("name and handle change, the ID stays: %q", lines[0])
	}
	if want := strings.ReplaceAll(strings.ReplaceAll(wantLines[1], "demo.trm.capability#0a01", "demo.trm.faehigkeit#0a01"), "demo.trm.old-slug#0a01", "demo.trm.faehigkeit#0a01"); lines[1] != want {
		t.Errorf("the pointers of an extension field heal, stale ones too, a pointer of another scope stays:\n got %q\nwant %q", lines[1], want)
	}
	for i := 2; i < len(wantLines); i++ {
		if lines[i] != wantLines[i] {
			t.Errorf("line %d is untouched: %q", i+1, lines[i])
		}
	}
	extension := readFile(t, root, "b/register.schema.toml")
	if want := strings.ReplaceAll(renameExtension, "demo.trm.capability#0a01", "demo.trm.faehigkeit#0a01"); extension != want {
		t.Errorf("the extension holds the new handle only: %s", extension)
	}
	for _, text := range []string{register, extension} {
		if strings.Contains(text, "demo.trm.capability") || strings.Contains(text, "demo.trm.old-slug") {
			t.Errorf("a trace of the old handle is left:\n%s", text)
		}
	}
	if strings.Contains(register, `"name": "Capability"`) || strings.Contains(register, `"avoid": ["Capability"`) {
		t.Errorf("no alias or avoid entry keeps the old name:\n%s", register)
	}
	show := run(t, root, "show", "0a01")
	if !strings.Contains(show, "demo.trm.faehigkeit") || strings.Contains(show, "Capability") {
		t.Errorf("show finds the term by its ID with the new name only: %s", show)
	}
	if old := run(t, root, "show", "Capability"); !strings.Contains(old, "exit: 3\n") {
		t.Errorf("the old name finds nothing any more: %s", old)
	}
	if readFile(t, root, "other/register.jsonl") != foreign || readFile(t, root, "docs/untouched-term.md") != "Capability stays demo.trm.capability#0a01 here.\n" {
		t.Error("nothing outside the register, the extension and the marker documents is written")
	}
}

func TestRenameCollectionRewritesMarkersOfTheMarkdownDocumentsOfTheRoot(t *testing.T) {
	root := renameRoot(t)
	out := run(t, root, "rename", "Entrances", "Gateways")
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "rewrote docs/guide.md") || !strings.Contains(out, "rewrote docs/deep/other.md") {
		t.Fatalf("rename lists the documents: %s", out)
	}
	wantGuide := strings.Replace(guideDoc, "<!-- okf:glossary demo.col.entrances -->\n- old", "<!-- okf:glossary demo.col.gateways -->\n- old", 1)
	if got := readFile(t, root, "docs/guide.md"); got != wantGuide {
		t.Errorf("the marker changes, the fenced example and every other byte stay:\n%s", got)
	}
	wantOther := strings.Replace(otherDoc, "okf:glossary demo.col.entrances -->\r\n", "okf:glossary demo.col.gateways -->\r\n", 1)
	if got := readFile(t, root, "docs/deep/other.md"); got != wantOther {
		t.Errorf("a marker of a nested document changes, another collection's marker and the CRLF stay: %q", got)
	}
	if readFile(t, root, "docs/notes.txt") != txtDoc || readFile(t, root, "docs/untouched-block.md") != "<!-- okf:glossary demo.col.exits -->\n<!-- /okf:glossary -->\n" {
		t.Error("a non-Markdown file and a block of another collection stay")
	}
	if register := readFile(t, root, "b/register.jsonl"); !strings.Contains(register, `"handle": "demo.col.gateways", "kind": "collection", "name": "Gateways"`) || strings.Contains(register, "demo.col.entrances") {
		t.Errorf("collection handle and name change:\n%s", register)
	}
}

func TestRenameRefusalsNameTheTermAndWriteNothing(t *testing.T) {
	for _, c := range []struct{ query, name, mention string }{
		{"Capability", "Module", "demo.trm.module#0a02"},    // another term's name
		{"Capability", "unit", "demo.trm.module#0a02"},      // its alias, case-blind
		{"Capability", "Component", "demo.trm.module#0a02"}, // its avoid entry
		{"Capability", "Gizmo!", "demo.trm.gizmo#0a03"},     // the same slug
		{"Capability", "Thing", "demo.trm.gizmo#0a03"},
		{"Capability", "Capability", "demo.trm.capability#0a01"}, // the name it has
		{"Module", "Widget", "demo.trm.gizmo#0a03"},
		{"Module", "Unit", "of the same term"},      // the term's own alias (D101)
		{"Module", "Component", "of the same term"}, // the term's own avoid entry
		{"2c03", "Whatever", "is a term reference"}, // references keep their handle
		{"AOS", "Whatever", "is a collection reference"},
		{"Entrances", "exits", "demo.col.exits#1c02"}, // slug of another collection
	} {
		t.Run(c.query+"-"+c.name, func(t *testing.T) {
			root := renameRoot(t)
			before := tree(t, root)
			out := run(t, root, "rename", c.query, c.name)
			_, stderr, _ := strings.Cut(out, "--- stderr\n")
			if strings.Contains(out, "exit: 0\n") || !strings.Contains(stderr, c.mention) {
				t.Errorf("exits non-zero and names %s: %s", c.mention, out)
			}
			if tree(t, root) != before {
				t.Error("a refused rename changes nothing")
			}
		})
	}
	root := renameRoot(t)
	for _, query := range []string{"Nothing", "demo.trm.capability#9999x"} {
		if out := run(t, root, "rename", query, "Whatever"); strings.Contains(out, "exit: 0\n") {
			t.Errorf("%q names no term or collection: %s", query, out)
		}
	}
}

func TestRenameDryRunWritesNothingAndJSONNamesBothHandles(t *testing.T) {
	root := renameRoot(t)
	before := tree(t, root)
	out := run(t, root, "rename", "Capability", "Ability", "--dry-run")
	if !strings.Contains(out, "would rename demo.trm.capability to demo.trm.ability#0a01") || !strings.Contains(out, "dry run: nothing is written") ||
		!strings.Contains(out, "+tier  = { type = \"enum\", enum_from = \"demo.trm.ability#0a01\" }") || tree(t, root) != before {
		t.Fatalf("a dry run prints the plan and the diffs and writes nothing: %s", out)
	}
	env := envelopeOf(t, run(t, root, "rename", "Entrances", "Gateways", "--json"))
	data := env["data"].(map[string]any)
	if env["ok"] != true || data["id"] != "1c01" || data["old_handle"] != "demo.col.entrances" || data["new_handle"] != "demo.col.gateways" || data["applied"] != true {
		t.Errorf("--json prints the IDs and both handles: %v", env)
	}
	if files := data["files"].([]any); len(files) != 2 {
		t.Errorf("--json lists the rewritten documents: %v", files)
	}
}

func TestRenameWritesNothingWhenADocumentChangedSincePlan(t *testing.T) {
	root := renameRoot(t)
	set, err := glossary.OpenAll(root)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := set.PlanRename(root, "Entrances", "Gateways", nil)
	if err != nil {
		t.Fatal(err)
	}
	before := tree(t, root)
	if err := os.WriteFile(filepath.Join(root, "docs/guide.md"), []byte(guideDoc+"edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before = strings.Replace(before, guideDoc, guideDoc+"edited\n", 1)
	if err := plan.Apply(root); okferr.As(err).Kind != okferr.Drift {
		t.Fatalf("a changed document is drift: %v", err)
	}
	if tree(t, root) != before || plan.Applied {
		t.Error("nothing is written, register included")
	}
}

// tree is every file of the root with its text, to compare two states.
func tree(t *testing.T, root string) string {
	t.Helper()
	var sb strings.Builder
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		sb.WriteString(path + "\n" + string(data) + "\x00")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

func TestRenameCaseOnlyKeepsTheHandleAndTheMarkers(t *testing.T) {
	root := renameRoot(t)
	out := run(t, root, "rename", "Capability", "capability")
	register := readFile(t, root, "b/register.jsonl")
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(register, `"handle": "demo.trm.capability", "kind": "term", "name": "capability"`) {
		t.Fatalf("the name changes, the handle stays: %s\n%s", out, register)
	}
	if readFile(t, root, "b/register.schema.toml") != renameExtension || strings.Count(register, "demo.trm.capability#0a01") != 2 {
		t.Error("no pointer changes when the handle stays")
	}
}

func TestRenameReportsAMarkerItCannotUse(t *testing.T) {
	root := renameRoot(t)
	broken := "<!-- okf:glossary demo.col.entrances -->\n<!-- /okf:glossary -->\n<!-- okf:glossary demo.col.exits -->\n"
	if err := os.WriteFile(filepath.Join(root, "docs/broken.md"), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	out := run(t, root, "rename", "Entrances", "Gateways")
	_, stderr, _ := strings.Cut(out, "--- stderr\n")
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(stderr, "docs/broken.md:3: the glossary block demo.col.exits is never closed") {
		t.Errorf("a marker problem of a changed document is reported: %s", out)
	}
	if got := readFile(t, root, "docs/broken.md"); got != strings.Replace(broken, "entrances", "gateways", 1) {
		t.Errorf("only the usable marker changes: %q", got)
	}
}

func TestRenameHealsAnExtensionPointerWithAnyKindPrefix(t *testing.T) {
	root := renameRoot(t)
	ext := renameExtension + "# stale: demo.col.capability#0a01\n"
	if err := os.WriteFile(filepath.Join(root, "b/register.schema.toml"), []byte(ext), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "rename", "Capability", "Ability")
	if got := readFile(t, root, "b/register.schema.toml"); strings.Contains(got, "capability") {
		t.Errorf("a pointer with a wrong prefix is healed as the register heals it: %s", got)
	}
}

func TestRenameLeavesDocumentsOfANestedCatalogueAlone(t *testing.T) {
	block := openEntrances + "- old\n" + closeBlock
	root := blockRoot(t, map[string]string{"docs/a.md": block, "nested/.okf.toml": "", "nested/b.md": block})
	out := run(t, root, "rename", "Entrances", "Gateways")
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "rewrote docs/a.md") {
		t.Fatalf("rename: %s", out)
	}
	if got := readFile(t, root, "docs/a.md"); !strings.Contains(got, "demo.col.gateways") {
		t.Errorf("the own document carries the new handle: %s", got)
	}
	if got := readFile(t, root, "nested/b.md"); got != block {
		t.Errorf("the nested catalogue's document stays byte for byte: %s", got)
	}
}
