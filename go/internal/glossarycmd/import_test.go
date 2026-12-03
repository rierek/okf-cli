package glossarycmd_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// importFixture is a sample Markdown glossary of the core's testdata, relative to this package.
func importFixture(name string) string {
	return filepath.Join("..", "glossary", "testdata", "import", name)
}

func TestImportReportsPerEntryAndWritesDrafts(t *testing.T) {
	root := rootCopy(t, "root")
	out := run(t, root, "import", importFixture("table.md"))
	for _, line := range []string{
		"imported Heron (grey) as draft\n", "imported Swift as draft\n", "imported Feder as draft\n",
		"skipped line 13: unreadable line: | broken row |\n",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("missing %q in %s", line, out)
		}
	}
	if !strings.Contains(out, "exit: 0\n") || strings.Contains(out, "dry run") {
		t.Errorf("a real run exits 0: %s", out)
	}
	if show := run(t, root, "show", "Swift"); !strings.Contains(show, "draft") || !strings.Contains(show, "demo.trm.swift") {
		t.Errorf("an imported term is a draft term of the register: %s", show)
	}
}

func TestImportTwiceImportsNothingAndNamesTheTermInTheWay(t *testing.T) {
	root := rootCopy(t, "root")
	file := filepath.Join(root, "b", "glossary.md")
	out := run(t, root, "import", file)
	if !strings.Contains(out, "imported Zork as draft\n") || !strings.Contains(out, "skipped line 2: Root: ") || !strings.Contains(out, "demo.trm.root#0a01") {
		t.Errorf("Zork is new, Root clashes with the term of the register: %s", out)
	}
	after := registerFile(t, root)
	out = run(t, root, "import", file)
	if strings.Contains(out, "imported") || !strings.Contains(out, "skipped line 1: Zork: ") || !strings.Contains(out, "skipped line 2: Root: ") {
		t.Errorf("the second run skips every entry: %s", out)
	}
	if registerFile(t, root) != after {
		t.Error("the second run wrote")
	}
}

func TestImportDryRunPrintsTheReportAsPlanAndWritesNothing(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	dry := run(t, root, "import", importFixture("table.md"), "--dry-run")
	golden(t, "import-dry-run-table", dry)
	if !strings.Contains(dry, "would import Swift as draft\n") || strings.Contains(dry, "imported ") {
		t.Errorf("a dry run writes nothing and says would import: %s", dry)
	}
	if registerFile(t, root) != before {
		t.Fatal("dry run wrote")
	}
	real := run(t, root, "import", importFixture("table.md"))
	report := func(s string) string {
		_, out, _ := strings.Cut(s, "--- stdout\n")
		out, _, _ = strings.Cut(out, "dry run:")
		out, _, _ = strings.Cut(out, "--- stderr\n")
		return out
	}
	if report(strings.ReplaceAll(dry, "would import ", "imported ")) != report(real) {
		t.Errorf("dry run and real run print one report:\n%s\n%s", dry, real)
	}
	if registerFile(t, root) == before {
		t.Error("the real run wrote nothing")
	}
}

func TestImportJSONListsImportedAndSkippedWithLines(t *testing.T) {
	root := rootCopy(t, "root")
	env := envelopeOf(t, run(t, root, "import", filepath.Join(root, "b", "glossary.md"), "--json"))
	data := env["data"].(map[string]any)
	imported, skipped := data["imported"].([]any), data["skipped"].([]any)
	if env["ok"] != true || data["shape"] != "linked" || data["applied"] != true || len(imported) != 1 || len(skipped) != 1 {
		t.Fatalf("%v", env)
	}
	first, second := imported[0].(map[string]any), skipped[0].(map[string]any)
	if first["line"] != float64(1) || first["name"] != "Zork" || first["handle"] != "demo.trm.zork" {
		t.Errorf("imported: %v", first)
	}
	if second["line"] != float64(2) || second["name"] != "Root" || second["term"] != "demo.trm.root#0a01" {
		t.Errorf("skipped: %v", second)
	}
}

func TestOtherVerbsNeverImportTheMarkdownGlossary(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	markdown := readFile(t, root, "b/glossary.md")
	for _, args := range [][]string{{"show", "Zork"}, {"list"}, {"validate"}, {"export"}, {"update"}} {
		run(t, root, args...)
		if registerFile(t, root) != before {
			t.Errorf("%v changed the register", args)
		}
		if readFile(t, root, "b/glossary.md") != markdown {
			t.Errorf("%v changed the Markdown glossary", args)
		}
	}
	run(t, root, "add", "--name", "Fresh", "--summary", "S.")
	if after := registerFile(t, root); strings.Contains(after, "Zork") || strings.Count(after, "\n") != strings.Count(before, "\n")+1 {
		t.Errorf("add writes its one term and nothing from the Markdown glossary:\n%s", after)
	}
}

func TestImportRefusesMissingFileAndFileWithoutEntries(t *testing.T) {
	root := rootCopy(t, "root")
	before := registerFile(t, root)
	for _, file := range []string{filepath.Join(root, "absent.md"), filepath.Join(root, "b", "register.jsonl")} {
		if out := run(t, root, "import", file); strings.Contains(out, "exit: 0\n") {
			t.Errorf("%s must fail: %s", file, out)
		}
	}
	if registerFile(t, root) != before {
		t.Error("a failed import wrote")
	}
}
