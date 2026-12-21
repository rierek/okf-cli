package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// acrossHost lays out a host in a temp dir: a user config (never the real one: XDG_CONFIG_HOME
// points at it) and the given files, paths relative to the dir.
func acrossHost(t testing.TB, config string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["config/okf/config.toml"] = config
	for name, text := range files {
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

func handles(res Result) []string {
	var out []string
	for _, h := range res.Hits {
		out = append(out, h.Handle+" "+h.Origin)
	}
	return out
}

const (
	hamRegister = `{"id": "1111", "kind": "term", "name": "Aktivität"}
{"id": "2222", "kind": "termref", "target": "softarch.trm.capability#9dc1", "reach": "term"}
{"id": "3333", "kind": "term", "name": "Cafe"}
`
	temRegister      = `{"id": "1111", "kind": "term", "name": "Aktivität"}` + "\n" + `{"id": "cafe", "kind": "term", "name": "Vorlage"}` + "\n"
	softarchRegister = `{"id": "9dc1", "kind": "term", "name": "Capability"}` + "\n" + `{"id": "aaaa", "kind": "term", "name": "Interface"}` + "\n"
)

func TestLookupStoredHandleOfAnotherScopeIsNoHit(t *testing.T) {
	data := `{"id": "1111", "handle": "other.trm.thing", "kind": "term", "name": "Thing"}
{"id": "2222", "handle": "demo.trm.old-name", "kind": "term", "name": "New name"}
`
	reg, _ := Read("demo", []byte(data))
	if res := reg.Lookup("other.trm.thing"); len(res.Hits) != 0 {
		t.Errorf("a stored handle of another scope answered: %v", handles(res))
	}
	if res := reg.Lookup("demo.trm.old-name"); len(res.Hits) != 1 || res.Hits[0].Match != MatchHandle {
		t.Errorf("a stale stored handle of the own scope must still answer: %v", handles(res))
	}
}

func TestOpenAllSkipsWhatTheHostCannotGive(t *testing.T) {
	root := acrossHost(t, "[registers]\nsoftarch = \"../../softarch.jsonl\"\nghost = \"../../gone.jsonl\"\ntorn = \"../../torn.jsonl\"\n", map[string]string{
		"root/.okf.toml": "[register]\nscope = \"ham\"\nfile = \"ham.jsonl\"\ninclude = [\"tem\", \"softarch\", \"ghost\", \"torn\", \"ham\", \"tem\", \"ghost\"]\n",
		"root/ham.jsonl": hamRegister,
		"softarch.jsonl": softarchRegister,
		"torn.jsonl":     "not json\n",
	})
	set, err := OpenAll(filepath.Join(root, "root"))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Others) != 1 || set.Others[0].Scope != "softarch" {
		t.Fatalf("only the mapped, readable register is read, got %+v", set.Others)
	}
	want := []string{
		"skip register 'tem': no entry in okf.config.toml",
		"skip register 'ghost': file " + filepath.Join(root, "gone.jsonl") + " does not exist",
	}
	if len(set.Notes) != 3 || set.Notes[0] != want[0] || set.Notes[1] != want[1] || !strings.HasPrefix(set.Notes[2], "skip register 'torn': ") {
		t.Errorf("notes %q, want %q and a skip note for torn", set.Notes, want)
	}
}

func TestOpenAllWithoutUserConfigMapsNothing(t *testing.T) {
	root := acrossHost(t, "", map[string]string{
		"root/.okf.toml": "[register]\nscope = \"ham\"\nfile = \"ham.jsonl\"\ninclude = [\"tem\"]\n",
		"root/ham.jsonl": hamRegister,
	})
	if err := os.Remove(filepath.Join(root, "config/okf/config.toml")); err != nil {
		t.Fatal(err)
	}
	set, err := OpenAll(filepath.Join(root, "root"))
	if err != nil || len(set.Others) != 0 || len(set.Notes) != 1 {
		t.Errorf("err %v, others %d, notes %q: want one skip note and no error", err, len(set.Others), set.Notes)
	}
}

func TestSetLookupReferencedAvailableAndBinding(t *testing.T) {
	root := acrossHost(t, "[registers]\ntem = \"../../tem.jsonl\"\nsoftarch = \"../../softarch.jsonl\"\n", map[string]string{
		"root/.okf.toml": "[register]\nscope = \"ham\"\nfile = \"ham.jsonl\"\ninclude = [\"tem\", \"softarch\"]\n",
		"root/ham.jsonl": hamRegister,
		"tem.jsonl":      temRegister,
		"softarch.jsonl": softarchRegister,
	})
	set, err := OpenAll(filepath.Join(root, "root"))
	if err != nil || len(set.Notes) != 0 {
		t.Fatalf("err %v, notes %q", err, set.Notes)
	}
	for _, c := range []struct {
		name      string
		query     string
		available bool
		want      []string
	}{
		{"name finds own only by default", "Aktivität", false, []string{"ham.trm.aktivitaet own"}},
		{"name over all registers", "Aktivität", true, []string{"ham.trm.aktivitaet own", "tem.trm.aktivitaet available"}},
		{"name of a referenced term", "Capability", false, []string{"softarch.trm.capability referenced"}},
		{"name of an unreferenced term is hidden", "Interface", false, nil},
		{"unreferenced term with available", "Interface", true, []string{"softarch.trm.interface available"}},
		{"bare ID lists every hit with its scope", "1111", false, []string{"ham.trm.aktivitaet own", "tem.trm.aktivitaet available"}},
		{"pointer reads the named register only", "tem.trm.x#1111", false, []string{"tem.trm.aktivitaet available"}},
		{"pointer through the own termref", "softarch.trm.capability#9dc1", false, []string{"softarch.trm.capability referenced"}},
		{"stale slug in a pointer", "softarch.trm.old#9dc1", false, []string{"softarch.trm.capability referenced"}},
		{"the scope is binding: ID of another register", "softarch.trm.x#cafe", false, nil},
		{"a name that looks like an ID and an ID that looks like a name", "cafe", false, []string{"ham.trm.cafe own", "tem.trm.vorlage available"}},
		{"bare handle of another register", "tem.trm.vorlage", false, []string{"tem.trm.vorlage available"}},
		{"termref entries of the own register are no foreign hit", "2222", false, []string{" own"}},
	} {
		got := handles(set.Lookup(c.query, c.available))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: Lookup(%q, %v) = %q, want %q", c.name, c.query, c.available, got, c.want)
		}
	}
}

func TestSetLookupKeepsDiscouragedNameNoteOnlyForVisibleHits(t *testing.T) {
	root := acrossHost(t, "[registers]\ntem = \"../../tem.jsonl\"\n", map[string]string{
		"root/.okf.toml": "[register]\nscope = \"ham\"\nfile = \"ham.jsonl\"\ninclude = [\"tem\"]\n",
		"root/ham.jsonl": hamRegister,
		"tem.jsonl":      `{"id": "3333", "kind": "term", "name": "Tea", "avoid": ["Chai"]}` + "\n",
	})
	set, _ := OpenAll(filepath.Join(root, "root"))
	if res := set.Lookup("Chai", false); len(res.Hits) != 0 || len(res.Notes) != 0 {
		t.Errorf("hidden hit leaked: %+v", res)
	}
	if res := set.Lookup("Chai", true); len(res.Hits) != 1 || len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "tem.trm.tea") {
		t.Errorf("want one hit and one note naming tem.trm.tea, got %+v", res)
	}
}

func TestOpenAllAtKCRootReadsPublishedCopiesAndNotTheMapping(t *testing.T) {
	root := acrossHost(t, "[registers]\ntem = \"../../elsewhere.jsonl\"\n", map[string]string{
		"kc/.okf.toml":          "[register.copies]\ntem = \"pub/tem.jsonl\"\nsoftarch = \"pub/softarch.jsonl\"\nlost = \"pub/lost.jsonl\"\n",
		"kc/pub/tem.jsonl":      temRegister,
		"kc/pub/softarch.jsonl": softarchRegister,
		"elsewhere.jsonl":       `{"id": "dddd", "kind": "term", "name": "Mapped copy"}` + "\n",
	})
	set, err := OpenAll(filepath.Join(root, "kc"))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Notes) != 1 || !strings.HasPrefix(set.Notes[0], "skip register 'lost': file ") || len(set.Own.Notes) != 0 {
		t.Errorf("notes %q own notes %q: want one skip note for lost and no note about a missing own register", set.Notes, set.Own.Notes)
	}
	if got := handles(set.Lookup("Interface", false)); !slices.Equal(got, []string{"softarch.trm.interface published"}) {
		t.Errorf("published copy not in view without --available: %q", got)
	}
	if got := handles(set.Lookup("Mapped copy", true)); got != nil {
		t.Errorf("the host mapping must not count at a KC root: %q", got)
	}
}

// The top-level [published] table is the write guard (bundle = source path), not the registers of
// the glossary: a root with both must open, and only [register.copies] marks a KC root.
func TestOpenAllIgnoresTheWriteGuardTable(t *testing.T) {
	guard := "[published]\nokf-tem = \"/src/tem\"\n"
	root := acrossHost(t, "", map[string]string{
		"kc/.okf.toml":     guard + "[register.copies]\ntem = \"pub/tem.jsonl\"\n",
		"kc/pub/tem.jsonl": temRegister,
		"guard/.okf.toml":  guard,
	})
	set, err := OpenAll(filepath.Join(root, "kc"))
	if err != nil {
		t.Fatalf("root with guard and copies: %v", err)
	}
	if !set.Published || len(set.Notes) != 0 || len(handles(set.Lookup("Aktivität", false))) == 0 {
		t.Errorf("published %v notes %q: want the copy read without a note", set.Published, set.Notes)
	}
	if set, err = OpenAll(filepath.Join(root, "guard")); err != nil || set.Published {
		t.Errorf("a root with only the guard is no KC root for the glossary: error %v", err)
	}
}

// Only a copies table with neither scope, file nor include means "a KC root without a register of
// its own"; a copies key of another type, or include next to copies, stays an error.
func TestDeclarationCopiesOnly(t *testing.T) {
	for _, c := range []struct {
		name     string
		register map[string]any
		declared bool
		wantErr  bool
	}{
		{"copies table only", map[string]any{"copies": map[string]any{"tem": "tem.jsonl"}}, false, false},
		{"copies key that is no table", map[string]any{"copies": "tem.jsonl"}, false, true},
		{"include next to copies", map[string]any{"copies": map[string]any{}, "include": []any{"tem"}}, false, true},
		{"own register next to copies", map[string]any{"scope": "ham", "file": "ham.jsonl", "copies": map[string]any{}}, true, false},
	} {
		_, _, ok, err := declaration(map[string]any{"register": c.register})
		if ok != c.declared || (err != nil) != c.wantErr {
			t.Errorf("%s: declared %v, error %v; want declared %v, error %v", c.name, ok, err, c.declared, c.wantErr)
		}
	}
}

// 0.3.1 read the published copies from the top-level `[published]` table; 0.3.2 reads them from
// `[register.copies]` and says so once, so a stale config is not silent. Write-guard entries (no
// .jsonl value) and a root without the table get no note.
func TestOpenAllNotesAnOldPublishedCopyTable(t *testing.T) {
	root := acrossHost(t, "", map[string]string{
		"old/.okf.toml":   "[published]\nham = \"published/ham.jsonl\"\ntem = \"published/tem.jsonl\"\n",
		"guard/.okf.toml": "[published]\nown = \"/src/own\"\n",
		"none/.okf.toml":  "",
	})
	set, err := OpenAll(filepath.Join(root, "old"))
	if err != nil {
		t.Fatal(err)
	}
	if n := countContaining(set.Notes, "[register.copies]"); n != 1 {
		t.Errorf("want one note naming [register.copies], got %d in %q", n, set.Notes)
	}
	if n := countContaining(set.Notes, `move them to [register.copies] (scope = "path") and delete them from [published]`); n != 1 {
		t.Errorf("the note does not say what to do: %q", set.Notes)
	}
	for _, dir := range []string{"guard", "none"} {
		set, err := OpenAll(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		if n := countContaining(set.Notes, "[register.copies]"); n != 0 {
			t.Errorf("%s: unexpected note in %q", dir, set.Notes)
		}
	}
}

func countContaining(notes []string, sub string) int {
	n := 0
	for _, s := range notes {
		if strings.Contains(s, sub) {
			n++
		}
	}
	return n
}
