package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The host of a foreign rename: an origin register "orig" and a dependent root "dep" that points
// at its term by `handle#id` in a term reference, a collection member and a foreign pointer field
// of the schema extension. The origin names the term "Old name" until the test renames it.
const (
	origRegister = `{"id": "aa11", "handle": "orig.trm.old-name", "kind": "term", "name": "Old name", "summary": "S.", "status": "approved"}` + "\n"
	depRegister  = `{"id": "1111", "handle": "dep.trm.local", "kind": "term", "name": "Local", "summary": "L.", "status": "approved", "needs": ["orig.trm.old-name#aa11"]}
{"id": "2222", "handle": "dep.col.set", "kind": "collection", "name": "Set", "summary": "C.", "members": ["3333"], "form": "list"}
{"id": "3333", "kind": "termref", "target": "orig.trm.old-name#aa11", "reach": "term"}
`
	depExtension = "[term.fields]\nneeds = { type = \"pointers\", scope = \"foreign\", target_kind = [\"term\"] }\n"
	depGuide     = "# Guide\n\n<!-- okf:glossary dep.col.set -->\n- Old name: S.\n<!-- /okf:glossary -->\n"
)

// survivalHost lays out the host in a temp dir and points the user config at it; mapped says
// whether the config maps the origin register. It returns the dir: roots are <dir>/orig and <dir>/dep.
func survivalHost(t *testing.T, mapped bool) string {
	t.Helper()
	dir := t.TempDir()
	config := "[registers]\n"
	if mapped {
		config += "orig = \"../../orig/register.jsonl\"\n"
	}
	for name, text := range map[string]string{
		"config/okf/config.toml":   config,
		"orig/.okf.toml":           "[register]\nscope = \"orig\"\nfile = \"register.jsonl\"\n",
		"orig/register.jsonl":      origRegister,
		"dep/.okf.toml":            "[register]\nscope = \"dep\"\nfile = \"register.jsonl\"\ninclude = [\"orig\"]\n",
		"dep/register.jsonl":       depRegister,
		"dep/register.schema.toml": depExtension,
		"dep/docs/guide.md":        depGuide,
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	return dir
}

// renamedHost is the host after the origin renamed the term: its handle is orig.trm.new-name now,
// the dependent root still holds orig.trm.old-name#aa11 three times.
func renamedHost(t *testing.T) (dep, orig string) {
	t.Helper()
	dir := survivalHost(t, true)
	orig = filepath.Join(dir, "orig")
	if out := run(t, orig, "rename", "Old name", "New name"); !strings.Contains(out, "exit: 0\n") {
		t.Fatalf("rename in the origin: %s", out)
	}
	return filepath.Join(dir, "dep"), orig
}

func TestForeignRenameTheIDAndTheOldPointerResolveTheBareOldHandleFindsNothing(t *testing.T) {
	dep, _ := renamedHost(t)
	for _, query := range []string{"aa11", "orig.trm.old-name#aa11", "orig.trm.new-name"} { // criteria 1, 2
		out := run(t, dep, "show", query)
		if !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "orig.trm.new-name#aa11") || !strings.Contains(out, "New name") {
			t.Errorf("show %s must resolve the renamed term: %s", query, out)
		}
	}
	out := run(t, dep, "show", "orig.trm.old-name") // criterion 3
	if strings.Contains(out, "exit: 0\n") || strings.Contains(out, "aa11") {
		t.Errorf("the bare old handle must find nothing: %s", out)
	}
}

func TestForeignRenameValidateWarnsOncePerStalePointerThenUpdateHealsIt(t *testing.T) {
	dep, orig := renamedHost(t)
	out := run(t, dep, "validate", "data")
	if strings.Count(out, "but that entry is now called") != 2 || !strings.Contains(out, "exit: 0\n") || // criterion 4: a warning, no error
		!strings.Contains(out, "warning: term dep.trm.local (register.jsonl, line 1) has the field needs pointing to another register by the handle orig.trm.old-name#aa11, but that entry is now called orig.trm.new-name#aa11") ||
		!strings.Contains(out, "warning: term reference 3333 (register.jsonl, line 3) has the field target pointing to another register by the handle orig.trm.old-name#aa11, but that entry is now called orig.trm.new-name#aa11") {
		t.Fatalf("validate data warns once for each stale pointer: %s", out)
	}

	foreign := tree(t, orig)
	out = run(t, dep, "update") // criteria 6, 7
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "healed 3333  target: orig.trm.old-name#aa11 to orig.trm.new-name#aa11") ||
		!strings.Contains(out, "docs/guide.md:3  dep.col.set  updated") {
		t.Fatalf("update heals the handles and regenerates the block: %s", out)
	}
	register := readFile(t, dep, "register.jsonl")
	if strings.Contains(register, "old-name") || strings.Count(register, "orig.trm.new-name#aa11") != 2 {
		t.Errorf("every stale handle is replaced: %s", register)
	}
	if !strings.Contains(readFile(t, dep, "docs/guide.md"), "New name") {
		t.Errorf("the block shows the renamed term: %s", readFile(t, dep, "docs/guide.md"))
	}
	if tree(t, orig) != foreign { // criterion 10
		t.Error("update changed a file outside the own root")
	}
	if out = run(t, dep, "validate", "data"); strings.Contains(out, "but that entry is now called") || !strings.Contains(out, "exit: 0\n") { // criterion 8
		t.Errorf("no stale-handle warning after update: %s", out)
	}
	if out = run(t, dep, "update"); strings.Contains(out, "healed") { // nothing left to heal
		t.Errorf("a second update heals nothing: %s", out)
	}
}

func TestForeignRenameUpdateDryRunWritesNothingAndJSONListsTheHealedPointers(t *testing.T) {
	dep, _ := renamedHost(t)
	before := tree(t, dep)
	out := run(t, dep, "update", "--dry-run")
	if tree(t, dep) != before || !strings.Contains(out, "would heal 3333") || !strings.Contains(out, "-{\"id\": \"3333\"") {
		t.Errorf("--dry-run prints the heal and the register diff and writes nothing: %s", out)
	}
	healed := envelopeOf(t, run(t, dep, "update", "--dry-run", "--json"))["data"].(map[string]any)["healed"].([]any)
	first := healed[0].(map[string]any)
	if len(healed) != 2 || first["id"] != "1111" || first["field"] != "needs" || first["to"] != "orig.trm.new-name#aa11" {
		t.Errorf("--json lists the healed pointers: %v", healed)
	}
}

func TestForeignRenameUnavailableRegisterIsANoteNotAnError(t *testing.T) {
	dir := survivalHost(t, false)
	dep := filepath.Join(dir, "dep")
	before := tree(t, dep)
	out := run(t, dep, "validate", "data") // criterion 5
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "note: skip register 'orig': no entry in okf.config.toml\n") || !strings.Contains(out, "validate data: 0 errors, 0 warnings") {
		t.Errorf("an unmapped register is a note: %s", out)
	}
	if out = run(t, dep, "update"); !strings.Contains(out, "exit: 0\n") || tree(t, dep) != before {
		t.Errorf("update leaves what it cannot check as it is: %s", out)
	}
}

func TestForeignRenameRenameHealsStaleForeignHandlesOfTheOwnRegister(t *testing.T) {
	dep, orig := renamedHost(t)
	foreign := tree(t, orig)
	out := run(t, dep, "rename", "Local", "Native") // criterion 9
	if !strings.Contains(out, "exit: 0\n") || !strings.Contains(out, "rewrote the pointers of 3333") {
		t.Fatalf("rename: %s", out)
	}
	register := readFile(t, dep, "register.jsonl")
	if strings.Contains(register, "old-name") || !strings.Contains(register, `"needs": ["orig.trm.new-name#aa11"]`) ||
		!strings.Contains(register, `"target": "orig.trm.new-name#aa11"`) || !strings.Contains(register, "dep.trm.native") {
		t.Errorf("the rename heals the stale foreign handles: %s", register)
	}
	if tree(t, orig) != foreign {
		t.Error("rename changed a file outside the own root")
	}
}

func TestRenameOfAnIDInSeveralRegistersListsEveryHitAndWritesNothing(t *testing.T) {
	dir := survivalHost(t, true)
	dep := filepath.Join(dir, "dep")
	twin := `{"id": "aa11", "handle": "dep.trm.twin", "kind": "term", "name": "Twin", "summary": "T.", "status": "approved"}` + "\n"
	if err := os.WriteFile(filepath.Join(dep, "register.jsonl"), []byte(depRegister+twin), 0o644); err != nil {
		t.Fatal(err)
	}
	before := tree(t, dep)
	out := run(t, dep, "rename", "aa11", "Other") // criterion 11
	if strings.Contains(out, "exit: 0\n") || !strings.Contains(out, `term "aa11" is ambiguous: dep.trm.twin#aa11, orig.trm.old-name#aa11`) {
		t.Errorf("rename refuses an ID of several registers and lists every hit: %s", out)
	}
	if tree(t, dep) != before {
		t.Error("a refused rename writes nothing")
	}
	// a scope-qualified query is no longer ambiguous
	if out = run(t, dep, "rename", "dep.trm.twin#aa11", "Other"); !strings.Contains(out, "exit: 0\n") {
		t.Errorf("handle#id names one register: %s", out)
	}
}
