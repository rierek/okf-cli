package glossary

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// rec is one register line: the defaults of the kind, then the given fields (a nil value drops a
// default).
func rec(kind string, fields map[string]any) string {
	m := map[string]any{"kind": kind}
	switch kind {
	case "term":
		m["summary"], m["status"] = "A term.", "draft"
	case "collection":
		m["summary"], m["form"], m["members"] = "A set.", "list", []string{"0a01"}
	}
	maps.Copy(m, fields)
	for k, v := range m {
		if v == nil {
			delete(m, k)
		}
	}
	if name, ok := m["name"].(string); ok && m["handle"] == nil && kind != "removed" {
		m["handle"] = "demo." + map[string]string{"term": "trm", "collection": "col"}[kind] + "." + Slug(name)
	}
	line, _ := json.Marshal(m)
	return string(line)
}

func dterm(id, name string, more ...map[string]any) string {
	fields := map[string]any{"id": id, "name": name}
	for _, m := range more {
		maps.Copy(fields, m)
	}
	return rec("term", fields)
}

type F = map[string]any

// dataRoot writes a root whose register holds the lines, and returns it.
func dataRoot(t *testing.T, ext string, lines ...string) string {
	t.Helper()
	files := map[string]string{"b/demo.jsonl": strings.Join(lines, "\n") + "\n"}
	if ext != "" {
		files["b/demo.schema.toml"] = ext
	}
	return writeRoot(t, t.TempDir(), registerToml, files)
}

func validateData(t *testing.T, ext string, lines ...string) *Report {
	t.Helper()
	report, err := Validate(dataRoot(t, ext, lines...), "data")
	if err != nil {
		t.Fatal(err)
	}
	return withFixes(t, report)
}

// wantFindings fails unless the findings of the severity are exactly one per wanted substring, in
// any order, each held by a finding of the form "subject | message".
func wantFindings(t *testing.T, report *Report, severity Severity, want ...string) {
	t.Helper()
	var got []string
	for _, f := range report.Findings {
		if f.Severity == severity {
			got = append(got, f.Subject+" | "+f.Message)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s findings:\n%s\nwant %d: %q", severity, strings.Join(got, "\n"), len(want), want)
		return
	}
	for _, w := range want {
		if !slices.ContainsFunc(got, func(g string) bool { return strings.Contains(g, w) }) {
			t.Errorf("no %s finding holds %q in:\n%s", severity, w, strings.Join(got, "\n"))
		}
	}
}

func TestDataCleanRegisterHasNoFinding(t *testing.T) {
	report := validateData(t, "",
		dterm("0a01", "Root", F{"status": "approved"}),
		dterm("0a02", "Leaf", F{"parents": []string{"0a01"}, "aliases": []Alias{{Name: "Blatt", Lang: "de"}}, "avoid": []string{"Twig"},
			"references": []Reference{{Type: "documentation", Target: "https://example.org/x"}}}),
		rec("collection", F{"id": "0b01", "name": "Set", "members": []string{"0a01", "0a02"}}),
		rec("collection", F{"id": "0b02", "name": "Empty set", "members": []string{}}),
		rec("removed", F{"id": "0c01"}),
		rec("termref", F{"id": "0d01", "target": "other.trm.x#1111"}),
	)
	if len(report.Findings) != 0 {
		t.Errorf("clean register: %v", report.Findings)
	}
}

func TestDataFieldFaults(t *testing.T) {
	long := "One. Two. Three. Four."
	for _, c := range []struct {
		name  string
		lines []string
		errs  []string
	}{
		{"term without name", []string{dterm("0a01", "x", F{"name": nil, "handle": "demo.trm.x"})}, []string{"0a01 | term 0a01 (b/demo.jsonl, line 1) is missing the required field name"}},
		{"term without summary", []string{dterm("0a01", "Root", F{"summary": nil})}, []string{"demo.trm.root | term demo.trm.root (b/demo.jsonl, line 1) is missing the required field summary"}},
		{"collection without name and summary", []string{rec("collection", F{"id": "0b01", "handle": "demo.col.x", "summary": nil}), dterm("0a01", "Root")},
			[]string{"collection 0b01 (b/demo.jsonl, line 1) is missing the required field name", "collection 0b01 (b/demo.jsonl, line 1) is missing the required field summary"}},
		{"collection without members", []string{rec("collection", F{"id": "0b01", "name": "Set", "members": nil}), dterm("0a01", "Root")}, []string{"demo.col.set | collection demo.col.set (b/demo.jsonl, line 1) is missing the required field members"}},
		{"collection without form", []string{rec("collection", F{"id": "0b01", "name": "Set", "form": nil}), dterm("0a01", "Root")}, []string{"is missing the required field form"}},
		{"status outside the choice", []string{dterm("0a01", "Root", F{"status": "5547"})}, []string{`demo.trm.root | term demo.trm.root (b/demo.jsonl, line 1) has the value "5547" in the field status, which is not allowed`}},
		{"status deprecated", []string{dterm("0a01", "Root", F{"status": "deprecated"})}, []string{"demo.trm.root | term demo.trm.root (b/demo.jsonl, line 1) has the status deprecated, which the register does not have"}},
		{"term without status", []string{dterm("0a01", "Root", F{"status": nil})}, []string{"is missing the required field status"}},
		{"bad form", []string{rec("collection", F{"id": "0b01", "name": "Set", "form": "grid"}), dterm("0a01", "Root")}, []string{`has the value "grid" in the field form`}},
		{"ID not four hex digits", []string{dterm("0A01", "Root"), dterm("12345", "Two")}, []string{`has the ID "0A01", which is not four hex`, `has the ID "12345", which is not four hex`}},
		{"unknown field", []string{dterm("0a01", "Root", F{"colour": "red"})}, []string{"demo.trm.root | term demo.trm.root (b/demo.jsonl, line 1) has the field colour, which the schema does not define"}},
		{"core field of another kind", []string{rec("collection", F{"id": "0b01", "name": "Set", "status": "draft"}), dterm("0a01", "Root")}, []string{"has the field status, which does not belong to a collection"}},
		{"field on a tombstone", []string{rec("removed", F{"id": "0c01", "name": "Old"})}, []string{"0c01 | removed entry 0c01 (b/demo.jsonl, line 1) has the field name, which does not belong to a removed entry"}},
		{"termref without target", []string{rec("termref", F{"id": "0d01"})}, []string{"is missing the required field target"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantFindings(t, validateData(t, "", c.lines...), SeverityError, c.errs...)
		})
	}
	t.Run("long summary warns only", func(t *testing.T) {
		report := validateData(t, "", dterm("0a01", "Root", F{"summary": long}), dterm("0a02", "Fine", F{"summary": "One! Two? Three."}))
		wantFindings(t, report, SeverityError)
		wantFindings(t, report, SeverityWarning, "demo.trm.root | term demo.trm.root (b/demo.jsonl, line 1) has a summary of 4 sentences; 3 at most are expected")
	})
}

func TestSentenceCount(t *testing.T) {
	for text, want := range map[string]int{"": 0, "  ": 0, "One.": 1, "One": 1, "One. Two": 2, "A. B! C? D.": 4, "Wait?! Yes.": 2, "v1.2 is out": 1} {
		if got := sentences(text); got != want {
			t.Errorf("sentences(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestDataHandEditedRegisterReportsOneErrorPerFault(t *testing.T) {
	report := validateData(t, "",
		dterm("0a01", "Alpha", F{"status": "5547"}),
		dterm("0a02", "Beta"),
		dterm("0a02", "Gamma"),
		dterm("0a03", "Delta", F{"summary": nil}),
	)
	wantFindings(t, report, SeverityError, `has the value "5547" in the field status`, "shares the ID 0a02 with another entry (lines 2, 3)", "demo.trm.delta | term demo.trm.delta (b/demo.jsonl, line 4) is missing the required field summary")
}

func TestDataBadValueLeavesSchemaCleanAndBadExtensionLeavesDataUnaffected(t *testing.T) {
	root := dataRoot(t, "[term.fields]\nowner = { type = \"string\" }\n", dterm("0a01", "Root", F{"status": "5547", "owner": "x"}))
	if report, err := Validate(root, "schema"); err != nil || len(report.Findings) != 0 {
		t.Errorf("validate schema with a bad value: %v, %v", report, err)
	}
	if report, err := Validate(root, "data"); err != nil || report.Count(SeverityError) != 1 {
		t.Errorf("validate data: %v, %v", report, err)
	}
}

func TestDataExtensionFieldsAreTypedAndKnown(t *testing.T) {
	ext := "[term.fields]\nowner = { type = \"string\" }\nlevel = { type = \"choice\", values = [\"a\", \"b\"] }\nflag = { type = \"bool\" }\ntags = { type = \"strings\" }\nsee = { type = \"pointer\", scope = \"register\", target_kind = [\"term\"] }\nsees = { type = \"pointers\", scope = \"register\", target_kind = [\"term\"] }\nreq = { type = \"string\", required = true }\n"
	good := dterm("0a01", "Root", F{"owner": "x", "level": "a", "flag": true, "tags": []string{"x"}, "see": "0a02", "sees": []string{"0a02"}, "req": "y"})
	if report := validateData(t, ext, good, dterm("0a02", "Two", F{"req": "z"})); len(report.Findings) != 0 {
		t.Errorf("good extension values: %v", report.Findings)
	}
	bad := dterm("0a01", "Root", F{"owner": 3, "level": "c", "flag": "yes", "tags": []any{"x", 1}, "see": "0b01", "sees": []string{"0a09"}})
	wantFindings(t, validateData(t, ext, bad, rec("collection", F{"id": "0b01", "name": "Set"})), SeverityError,
		"has the field owner with the wrong kind of value; it must be text", `has the value "c" in the field level, which is not allowed`, "has the field flag with the wrong kind of value; it must be true or false", "has the field tags with the wrong kind of value; it must be a list of texts",
		"has the field see pointing to 0b01, which is a collection", "has the field sees pointing to 0a09, which no entry of this register has", "is missing the required field req")
	wantFindings(t, validateData(t, ext, dterm("0a01", "Root", F{"req": ""})), SeverityError, "is missing the required field req")
}

func TestDataPointers(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []string
		errs  []string
	}{
		{"missing parent", []string{dterm("0a01", "Root", F{"parents": []string{"0a09"}})}, []string{"demo.trm.root | term demo.trm.root (b/demo.jsonl, line 1) has the field parents pointing to 0a09, which no entry of this register has"}},
		{"parent of the wrong kind", []string{dterm("0a01", "Root", F{"parents": []string{"0b01"}}), rec("collection", F{"id": "0b01", "name": "Set"})},
			[]string{"has the field parents pointing to 0b01, which is a collection, not one of the kinds it may point to (term or termref)"}},
		{"parent is a colref", []string{dterm("0a01", "Root", F{"parents": []string{"0b01"}}), rec("colref", F{"id": "0b01", "name": "Far", "target": "x.col.far#2222"})},
			[]string{"has the field parents pointing to 0b01, which is a collection reference"}},
		{"member missing", []string{rec("collection", F{"id": "0b01", "name": "Set", "members": []string{"0a09"}})}, []string{"has the field members pointing to 0a09, which no entry of this register has"}},
		{"member is a tombstone", []string{rec("collection", F{"id": "0b01", "name": "Set", "members": []string{"0c01"}}), rec("removed", F{"id": "0c01"})},
			[]string{"has the field members pointing to 0c01, which was removed"}},
		{"parent is a tombstone", []string{dterm("0a01", "Root", F{"parents": []string{"0c01"}}), rec("removed", F{"id": "0c01"})},
			[]string{"has the field parents pointing to 0c01, which was removed"}},
		{"tombstone without pointer", []string{dterm("0a01", "Root"), rec("removed", F{"id": "0c01"})}, nil},
		{"term reference is a parent", []string{dterm("0a01", "Root", F{"parents": []string{"0d01"}}), rec("termref", F{"id": "0d01", "target": "x.trm.far#2222"})}, nil},
		{"parent ID is no ID", []string{dterm("0a01", "Root", F{"parents": []string{"root"}})}, []string{"has the field parents pointing to root, which no entry of this register has"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantFindings(t, validateData(t, "", c.lines...), SeverityError, c.errs...)
		})
	}
}

func TestDataTombstoneIDIsNotGivenOutAgain(t *testing.T) {
	report := validateData(t, "", rec("removed", F{"id": "0c01"}), dterm("0c01", "Back"))
	wantFindings(t, report, SeverityError, "uses the ID 0c01, which belonged to an entry that was removed (lines 1, 2)")
	// two tombstones of one ID are a plain duplicate
	wantFindings(t, validateData(t, "", rec("removed", F{"id": "0c01"}), rec("removed", F{"id": "0c01"})), SeverityError, "shares the ID 0c01 with another entry")
}

func TestDataHierarchy(t *testing.T) {
	approved, draft := F{"status": "approved"}, F{"status": "draft"}
	t.Run("approved term under a draft parent", func(t *testing.T) {
		report := validateData(t, "",
			dterm("0a01", "Parent", draft),
			dterm("0a02", "Child", approved, F{"parents": []string{"0a01"}}),
			dterm("0a03", "Draft child", draft, F{"parents": []string{"0a01"}}),
			dterm("0a04", "Approved parent", approved),
			dterm("0a05", "Fine", approved, F{"parents": []string{"0a04"}}),
		)
		wantFindings(t, report, SeverityError, "demo.trm.child | term demo.trm.child (b/demo.jsonl, line 2) is approved, but its parent term demo.trm.parent is still a draft")
	})
	t.Run("cycles", func(t *testing.T) {
		report := validateData(t, "",
			dterm("0a01", "A", F{"parents": []string{"0a02"}}),
			dterm("0a02", "B", F{"parents": []string{"0a03"}}),
			dterm("0a03", "C", F{"parents": []string{"0a01", "0a04"}}),
			dterm("0a04", "D"),
			dterm("0a05", "Self", F{"parents": []string{"0a05"}}),
			dterm("0a06", "Child of cycle", F{"parents": []string{"0a01"}}),
		)
		wantFindings(t, report, SeverityError,
			"is part of a loop of parent links: demo.trm.a -> demo.trm.b -> demo.trm.c -> demo.trm.a",
			"is part of a loop of parent links: demo.trm.self -> demo.trm.self")
	})
	t.Run("a diamond is no cycle", func(t *testing.T) {
		report := validateData(t, "",
			dterm("0a01", "Top"),
			dterm("0a02", "Left", F{"parents": []string{"0a01"}}),
			dterm("0a03", "Right", F{"parents": []string{"0a01"}}),
			dterm("0a04", "Bottom", F{"parents": []string{"0a02", "0a03"}}),
		)
		wantFindings(t, report, SeverityError)
	})
}

func TestDataWordsAreUniqueOverNamesAliasesAndAvoid(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"name and alias", []string{dterm("0a01", "Capability"), dterm("0a02", "Other", F{"aliases": []Alias{{Name: "capability"}}})}, "name \"Capability\" of demo.trm.capability; alias \"capability\" of demo.trm.other"},
		{"two terms avoid one word", []string{dterm("0a01", "A", F{"avoid": []string{"Zq"}}), dterm("0a02", "B", F{"avoid": []string{"zq"}})}, "avoid entry \"Zq\" of demo.trm.a; avoid entry \"zq\" of demo.trm.b"},
		{"name and avoid", []string{dterm("0a01", "A"), dterm("0a02", "B", F{"avoid": []string{"A"}})}, "name \"A\" of demo.trm.a; avoid entry \"A\" of demo.trm.b"},
		{"same slug", []string{dterm("0a01", "Core Schema"), dterm("0a02", "B", F{"aliases": []Alias{{Name: "core-schema"}}})}, "alias \"core-schema\""},
		{"umlaut slug", []string{dterm("0a01", "Aktivität"), dterm("0a02", "B", F{"avoid": []string{"Aktivitaet"}})}, "avoid entry \"Aktivitaet\""},
		{"own alias spelled like the name", []string{dterm("0a01", "Bar", F{"aliases": []Alias{{Name: "bar", Lang: "de"}}})}, "name \"Bar\" of demo.trm.bar; alias \"bar\" of demo.trm.bar"},
		{"one alias in two languages", []string{dterm("0a01", "Bar", F{"aliases": []Alias{{Name: "Baz", Lang: "de"}, {Name: "Baz", Lang: "fr"}}})}, "alias \"Baz\" of demo.trm.bar; alias \"Baz\" of demo.trm.bar"},
		{"words without letters", []string{dterm("0a01", "!!", F{"handle": "demo.trm.x"}), dterm("0a02", "B", F{"avoid": []string{"!!"}})}, "name \"!!\""},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantFindings(t, validateData(t, "", c.lines...), SeverityError, c.want)
		})
	}
	t.Run("a verbatim duplicate line is one error", func(t *testing.T) {
		line := dterm("0a01", "Alpha", F{"avoid": []string{"Zq"}})
		wantFindings(t, validateData(t, "", line, line), SeverityError, "shares the ID 0a01 with another entry (lines 1, 2)")
	})
	t.Run("different words and a collection of the same name are no clash", func(t *testing.T) {
		report := validateData(t, "", dterm("0a01", "Alpha"), dterm("0a02", "Beta", F{"aliases": []Alias{{Name: "B"}}, "avoid": []string{"Bet"}}),
			rec("collection", F{"id": "0b01", "name": "Alpha"}))
		wantFindings(t, report, SeverityError)
	})
}

func TestDataReferences(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "docs", "a.md")
	catalogue := t.TempDir()
	if err := os.MkdirAll(filepath.Join(catalogue, "okf-cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{repo, filepath.Join(catalogue, "okf-cli", "x.md")} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	os.MkdirAll(filepath.Join(config, "okf"), 0o755)
	os.WriteFile(filepath.Join(config, "okf", "config.toml"), []byte("root = "+`"`+catalogue+`"`+"\n"), 0o644)

	refs := func(extension string, rs ...Reference) *Report {
		writeRoot(t, root, registerToml, map[string]string{"b/demo.jsonl": dterm("0a01", "Root", F{"references": rs}) + "\n", "b/demo.schema.toml": extension})
		report, err := Validate(root, "data")
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	wantFindings(t, refs("", Reference{"documentation", "docs/a.md"}, Reference{"code", "docs/a.md#section"}, Reference{"architecture", "/okf-cli/x.md"},
		Reference{"documentation", "/okf-cli/"}, Reference{"documentation", "https://example.org/nowhere"}, Reference{"documentation", "FTP://h/p"}, Reference{"documentation", "mailto:a@b.example"}), SeverityError)
	wantFindings(t, refs("", Reference{"documentation", "../outside.md"}, Reference{"documentation", "docs/../../outside.md"}, Reference{"documentation", "/../x"}), SeverityError,
		`has reference 1 with the target "../outside.md", which points outside the repository`, `has reference 2 with the target "docs/../../outside.md", which points outside the repository`, `has reference 3 with the target "/../x", which points outside the catalogue`)
	wantFindings(t, refs("", Reference{"documentation", "docs/missing.md"}, Reference{"documentation", "/okf-cli/missing.md"}), SeverityError,
		`has reference 1 with the target "docs/missing.md", which does not exist in the repository`, `has reference 2 with the target "/okf-cli/missing.md", which does not exist in the catalogue`)
	wantFindings(t, refs("", Reference{"decision", "https://example.org"}), SeverityError, `demo.trm.root | term demo.trm.root (b/demo.jsonl, line 1) has reference 1 with the type "decision"`)
	wantFindings(t, refs("[references]\ntypes = [\"decision\"]\n", Reference{"decision", "https://example.org"}), SeverityError)
	wantFindings(t, refs("", Reference{"code", ""}), SeverityError, "has reference 1 without a target")

	t.Run("a root that is a catalogue resolves catalogue paths in itself", func(t *testing.T) {
		os.WriteFile(filepath.Join(config, "okf", "config.toml"), nil, 0o644)
		defer os.WriteFile(filepath.Join(config, "okf", "config.toml"), []byte("root = \""+catalogue+"\"\n"), 0o644)
		kc := writeRoot(t, t.TempDir(), registerToml+"[register.copies]\nother = \"p/other.jsonl\"\n", map[string]string{
			"b/demo.jsonl": dterm("0a01", "Root", F{"references": []Reference{{"documentation", "/a/b.md"}, {"documentation", "/a/missing.md"}}}) + "\n", "a/b.md": ""})
		report, err := Validate(kc, "data")
		if err != nil {
			t.Fatal(err)
		}
		wantFindings(t, report, SeverityError, `has reference 2 with the target "/a/missing.md", which does not exist in the catalogue`)
		for _, n := range report.Notes {
			if strings.Contains(n, "catalogue paths are not checked") {
				t.Errorf("a catalogue root needs no user config: note %q", n)
			}
		}
	})
	t.Run("no catalogue known: note, no finding", func(t *testing.T) {
		os.Remove(filepath.Join(config, "okf", "config.toml"))
		defer os.WriteFile(filepath.Join(config, "okf", "config.toml"), []byte("root = \""+catalogue+"\"\n"), 0o644)
		report := refs("", Reference{"documentation", "/nowhere"})
		if len(report.Findings) != 0 || len(report.Notes) != 1 || !strings.Contains(report.Notes[0], "catalogue paths are not checked") {
			t.Errorf("findings %v, notes %v", report.Findings, report.Notes)
		}
	})
}

func TestDataFaultyExtensionSilencesUnknownFieldsAndSaysSo(t *testing.T) {
	ext := "[tem.fields]\nowner = { type = \"string\" }\n" // misspelled table: owner is lost
	report := validateData(t, ext, dterm("0a01", "Root", F{"owner": "x", "colour": "red"}), dterm("0a02", "Two", F{"status": "5547"}))
	wantFindings(t, report, SeverityError, `has the value "5547" in the field status`)
	if len(report.Notes) != 1 || !strings.Contains(report.Notes[0], "b/demo.schema.toml has faults") {
		t.Errorf("notes = %v", report.Notes)
	}
	if report := validateData(t, "", dterm("0a01", "Root", F{"colour": "red"})); len(report.Notes) != 0 {
		t.Errorf("a good schema gave notes: %v", report.Notes)
	}
}

func TestDataWithoutRegisterOrFileChecksNothing(t *testing.T) {
	report, err := Validate(writeRoot(t, t.TempDir(), "", nil), "data")
	if err != nil || len(report.Findings) != 0 {
		t.Errorf("%v, %v", report, err)
	}
}

// fieldOrder (form_test.go ties it to the Record fields and to the order of the schema) holds no
// field that the core schema lacks.
func TestFieldOrderHoldsNoFieldTheCoreSchemaLacks(t *testing.T) {
	var names []string
	for _, kind := range kinds {
		for _, f := range core().Fields[kind] {
			names = append(names, f.Name)
		}
	}
	for _, name := range fieldOrder {
		if !slices.Contains(names, name) {
			t.Errorf("fieldOrder has %q, no kind of the core schema has it", name)
		}
	}
}

func TestHandlePrefixComesFromTheCoreSchemaAndFitsTheHandlePattern(t *testing.T) {
	for kind, prefix := range map[Kind]string{KindTerm: "trm", KindCollection: "col", KindColRef: "col"} {
		if got := core().Prefix[kind]; got != prefix {
			t.Errorf("prefix of %s = %q, want %q", kind, got, prefix)
		}
		if h := Handle("demo", kind, "X"); !handleHead.MatchString(h) {
			t.Errorf("handle %q does not match the handle pattern", h)
		}
	}
	for _, kind := range []Kind{KindTermRef, KindRemoved} {
		if h := Handle("demo", kind, "X"); h != "" {
			t.Errorf("%s has handle %q", kind, h)
		}
	}
}

func TestExtensionSchemaGaps(t *testing.T) {
	for _, c := range []struct{ ext, want string }{
		{"[term]\nfields = 1\n", "[term.fields] is not a table"},
		{"term = {}\n", "table [term] has no [term.fields] table"},
		{"[references]\ntypes = [\"a\", \"a\"]\n", `lists the type "a" twice`},
		{"[references]\ntypes = [\"a\"]\ntypez = 1\n", "key \"typez\" is unknown"},
		{"[term.fields]\nx = { type = \"string\", system = true }\n", "field term.x sets the attribute \"system\""},
		{"[term.fields]\nx = { type = \"id\" }\n", "field term.x has the type \"id\""},
		{"[term.fields]\nx = { type = \"handle\" }\n", "field term.x has the type \"handle\""},
		{"[term.fields]\nx = { type = \"aliases\" }\n", "field term.x has the type \"aliases\""},
		{"[collection.fields]\nx = { type = \"references\", values = [\"a\"] }\n", "field collection.x has the type \"references\""},
		{"[term.fields]\nx = { type = \"string\", target_kind = [\"term\"] }\n", "field term.x has a target_kind, which only pointers use"},
		{"[term.fields]\nx = { type = \"string\", scope = \"register\" }\n", "field term.x has a scope, which only pointers use"},
		{"[term.fields]\nx = { type = \"pointer\", target_kind = [\"term\"] }\n", "field term.x is a pointer without a scope"},
	} {
		got := messages(validateWith(t, registerToml, c.ext, "schema"), SeverityError)
		if !strings.Contains(got, c.want) {
			t.Errorf("extension %q: errors = %q, want %q", c.ext, got, c.want)
		}
	}
	// a core type is named once, whatever the order
	got := messages(validateWith(t, registerToml, "[references]\ntypes = [\"code\", \"a\", \"a\"]\n", "schema"), SeverityError)
	if strings.Count(got, "\n") != 1 || !strings.Contains(got, "lists the type \"code\", which the register already has") || !strings.Contains(got, "lists the type \"a\" twice") {
		t.Errorf("errors = %q", got)
	}
}
