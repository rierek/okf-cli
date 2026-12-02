package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fixture(t *testing.T) (*Register, []byte) {
	t.Helper()
	data, err := os.ReadFile("testdata/register.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	reg, err := Read("demo", data)
	if err != nil {
		t.Fatal(err)
	}
	return reg, data
}

func TestReadFixtureHoldsAllFiveKindsSortedByID(t *testing.T) {
	reg, data := fixture(t)
	var kinds []Kind
	var ids []string
	for _, rec := range reg.Records {
		kinds = append(kinds, rec.Kind)
		ids = append(ids, rec.ID)
	}
	for _, want := range []Kind{KindTerm, KindCollection, KindTermRef, KindColRef, KindRemoved} {
		if !slices.Contains(kinds, want) {
			t.Errorf("fixture read has no %s record", want)
		}
	}
	if !slices.IsSorted(ids) {
		t.Errorf("records are not sorted by ID: %v", ids)
	}
	// the fixture file itself is sorted line by line: what `LC_ALL=C sort -c` accepts
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if !slices.IsSorted(lines) {
		t.Error("fixture lines are not in sort order")
	}
	root := reg.ByID("0a01")[0]
	if root.Aliases[1] != (Alias{Name: "Wurzel", Lang: "de"}) || root.Avoid[0] != "base dir" ||
		root.References[0].Type != "documentation" || root.Extra["aos_part"] != "other.trm.part#abcd" {
		t.Errorf("typed fields or extension field lost: %+v", root)
	}
}

func TestReadSortsAndKeepsRepeatedID(t *testing.T) {
	data := `{"id": "2222", "kind": "term", "name": "B"}
{"id": "1111", "kind": "term", "name": "First"}
{"id": "1111", "kind": "term", "name": "Second"}
`
	reg, err := Read("demo", []byte(data))
	if err != nil {
		t.Fatalf("a repeated ID must not fail the read: %v", err)
	}
	got := reg.ByID("1111")
	if len(got) != 2 || got[0].Name != "First" || got[1].Name != "Second" || got[1].Line != 3 {
		t.Errorf("both records of the repeated ID expected in file order, got %+v", got)
	}
	if reg.Records[0].ID != "1111" || reg.Records[2].ID != "2222" {
		t.Errorf("records not sorted: %+v", reg.Records)
	}
}

func TestReadRejectsBrokenRecords(t *testing.T) {
	for _, line := range []string{`{"id": "1111", "kind": "thing"}`, `{"kind": "term"}`, `not json`, `{"id": "1111", "kind": "term", "aliases": "x"}`} {
		if _, err := Read("demo", []byte("\n"+line+"\n")); err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%s: want an error naming line 2, got %v", line, err)
		}
	}
}

func TestHandleRule(t *testing.T) {
	for _, c := range []struct {
		kind Kind
		name string
		want string
	}{
		{KindTerm, "Fähigkeit", "okfcli.trm.faehigkeit"},
		{KindTerm, "Größe", "okfcli.trm.groesse"},
		{KindTerm, "okf.toml", "okfcli.trm.okf-toml"},
		{KindTerm, "Café  au lait!", "okfcli.trm.cafe-au-lait"},
		{KindCollection, "Register entries", "okfcli.col.register-entries"},
		{KindColRef, "AOS methodology", "okfcli.col.aos-methodology"},
		{KindTermRef, "", ""},
		{KindRemoved, "", ""},
	} {
		if got := Handle("okfcli", c.kind, c.name); got != c.want {
			t.Errorf("Handle(%s, %q) = %q, want %q", c.kind, c.name, got, c.want)
		}
	}
}

func TestHandleOfUsesTheScopeOfTheRegister(t *testing.T) {
	reg, _ := fixture(t)
	reg.Scope = "renamed"
	if got := reg.HandleOf(reg.ByID("0a01")[0]); got != "renamed.trm.root" {
		t.Errorf("handle %q keeps the scope of the stored handle", got)
	}
}

func openRoot(t *testing.T, okfToml string, files map[string]string) (*Register, error) {
	t.Helper()
	root := t.TempDir()
	files[".okf.toml"] = okfToml
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Open(root)
}

func TestOpenTakesScopeFromOkfToml(t *testing.T) {
	reg, err := openRoot(t, "[register]\nscope = \"okfcli\"\nfile = \"b/register.jsonl\"\n",
		map[string]string{"b/register.jsonl": `{"id": "1111", "kind": "term", "name": "Root"}` + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	if reg.Scope != "okfcli" || len(reg.Records) != 1 || len(reg.Notes) != 0 {
		t.Errorf("scope %q, %d records, notes %v", reg.Scope, len(reg.Records), reg.Notes)
	}
	if hit := reg.Lookup("Root").Hits[0]; hit.Handle != "okfcli.trm.root" || hit.Scope != "okfcli" {
		t.Errorf("hit %+v does not carry the own scope", hit)
	}
}

func TestOpenWithoutRegisterIsEmptyWithNotesAndIgnoresMarkdown(t *testing.T) {
	markdown := map[string]string{"b/glossary.md": "- **Root** — the directory.\n"}
	for _, toml := range []string{"", "[register]\nscope = \"okfcli\"\nfile = \"b/register.jsonl\"\n"} {
		reg, err := openRoot(t, toml, markdown)
		if err != nil {
			t.Fatal(err)
		}
		if len(reg.Records) != 0 || len(reg.Notes) != 1 {
			t.Errorf("config %q: records %d, notes %v; want an empty register and one note", toml, len(reg.Records), reg.Notes)
		}
		if res := reg.Lookup("Root"); len(res.Hits) != 0 || len(res.Removed) != 0 {
			t.Errorf("config %q: Markdown glossary supplied %+v", toml, res)
		}
	}
}

func TestOpenRejectsBadRegisterTable(t *testing.T) {
	for _, toml := range []string{
		"[register]\nscope = \"Okf Cli\"\nfile = \"r.jsonl\"\n",
		"[register]\nfile = \"r.jsonl\"\n",
		"[register]\nscope = \"okfcli\"\n",
		"[register]\nscope = \"okfcli\"\nfile = \"../r.jsonl\"\n",
	} {
		if _, err := openRoot(t, toml, map[string]string{}); err == nil {
			t.Errorf("%q: want an error", toml)
		}
	}
}

func TestLookup(t *testing.T) {
	reg, _ := fixture(t)
	for _, c := range []struct {
		query string
		id    string
		how   Match
	}{
		{"Root", "0a01", MatchName},
		{"root", "0a01", MatchName},
		{"Catalogue Root", "0a01", MatchAlias},
		{"wurzel", "0a01", MatchAlias},
		{"demo.trm.root", "0a01", MatchHandle},
		{"0a01", "0a01", MatchID},
		{"demo.trm.stale-slug#0a01", "0a01", MatchID},
		{"okf.toml", "3d04", MatchName},
		{"AOS methodology", "4e05", MatchName},
		{"demo.col.configuration", "1b02", MatchHandle},
		{"2c03", "2c03", MatchID},
		{"base dir", "0a01", MatchAvoid},
	} {
		res := reg.Lookup(c.query)
		if len(res.Hits) != 1 || res.Hits[0].Record.ID != c.id || res.Hits[0].Match != c.how || res.Hits[0].Origin != OriginOwn {
			t.Errorf("Lookup(%q) = %+v, want %s by %s", c.query, res.Hits, c.id, c.how)
		}
	}
}

func TestLookupDiscouragedNameNotesTheRightTerm(t *testing.T) {
	reg, _ := fixture(t)
	res := reg.Lookup("Base Dir")
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "demo.trm.root") {
		t.Errorf("notes %v: want one warning that names the right term", res.Notes)
	}
	if len(reg.Lookup("Root").Notes) != 0 {
		t.Error("a name must not warn")
	}
}

func TestLookupListsEveryHit(t *testing.T) {
	data := `{"id": "1111", "kind": "term", "name": "Record"}
{"id": "2222", "kind": "term", "name": "Entry", "aliases": [{"name": "record"}]}
{"id": "3333", "kind": "term", "name": "Row", "avoid": ["Record"]}
`
	reg, _ := Read("demo", []byte(data))
	hits := reg.Lookup("record").Hits
	if len(hits) != 3 || hits[0].Match != MatchName || hits[1].Match != MatchAlias || hits[2].Match != MatchAvoid {
		t.Errorf("want name, alias and avoid hit in ID order, got %+v", hits)
	}
}

func TestLookupOfRemovedID(t *testing.T) {
	reg, _ := fixture(t)
	res := reg.Lookup("5f06")
	if len(res.Hits) != 0 || len(res.Removed) != 1 || res.Removed[0].ID != "5f06" {
		t.Errorf("tombstone ID: %+v", res)
	}
	if res := reg.Lookup("demo.trm.x#5f06"); len(res.Removed) != 1 {
		t.Errorf("pointer to tombstone: %+v", res)
	}
	if res := reg.Lookup("other.trm.x#5f06"); len(res.Removed) != 0 || len(res.Hits) != 0 {
		t.Errorf("a pointer of another scope is no entry here: %+v", res)
	}
	if res := reg.Lookup("beef"); len(res.Hits)+len(res.Removed) != 0 {
		t.Errorf("unknown ID: %+v", res)
	}
}

func TestPointer(t *testing.T) {
	reg, _ := fixture(t)
	for id, want := range map[string]string{"0a01": "demo.trm.root", "2c03": "other.trm.capability#9dc1", "1b02": "demo.col.configuration"} {
		if got, ok := reg.Pointer(id); !ok || got != want {
			t.Errorf("Pointer(%s) = %q, %v; want %q", id, got, ok, want)
		}
	}
	if _, ok := reg.Pointer("ffff"); ok {
		t.Error("Pointer of an unknown ID must not resolve")
	}
	if _, ok := reg.Pointer("5f06"); ok {
		t.Error("Pointer of a tombstone must not resolve")
	}
}
