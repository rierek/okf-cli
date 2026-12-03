package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const registerToml = "[register]\nscope = \"demo\"\nfile = \"b/demo.jsonl\"\n"

// writeRoot writes the files into the root (b/demo.jsonl is the register file) and returns it.
func writeRoot(t *testing.T, root, okfToml string, extra map[string]string) string {
	t.Helper()
	files := map[string]string{".okf.toml": okfToml, "b/demo.jsonl": ""}
	for name, content := range extra {
		files[name] = content
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// withFixes fails the test for a finding that says no fix: every finding names what to do.
func withFixes(t *testing.T, report *Report) *Report {
	t.Helper()
	for _, f := range report.Findings {
		if f.Fix == "" {
			t.Errorf("finding without a fix: %+v", f)
		}
	}
	return report
}

func validateWith(t *testing.T, okfToml string, extension string, names ...string) *Report {
	t.Helper()
	files := map[string]string{}
	if extension != "" {
		files["b/demo.schema.toml"] = extension
	}
	report, err := Validate(writeRoot(t, t.TempDir(), okfToml, files), names...)
	if err != nil {
		t.Fatal(err)
	}
	return withFixes(t, report)
}

func messages(report *Report, severity Severity) string {
	var out []string
	for _, f := range report.Findings {
		if f.Severity == severity {
			out = append(out, f.Subject+" | "+f.Message)
		}
	}
	return strings.Join(out, "\n")
}

func TestCoreSchemaIsShippedWithFixedFields(t *testing.T) {
	s := CoreSchema()
	for kind, names := range map[Kind][]string{
		KindTerm:       {"name", "summary", "description", "status", "parents", "aliases", "avoid", "references"},
		KindCollection: {"name", "summary", "description", "members", "form", "names_lang"},
	} {
		for _, name := range names {
			if _, ok := s.Field(kind, name); !ok {
				t.Errorf("core schema has no %s.%s", kind, name)
			}
		}
	}
	if f, _ := s.Field(KindTerm, "summary"); !f.Required || f.Type != "text" || f.MaxSentences != 3 {
		t.Errorf("term.summary = %+v, want required text of at most three sentences", f)
	}
	if f, _ := s.Field(KindTerm, "parents"); f.Type != "pointers" || !slices.Equal(f.TargetKind, []string{"term", "termref"}) {
		t.Errorf("term.parents = %+v, want pointers to term, termref", f)
	}
}

func TestExtensionFileLiesBesideTheRegister(t *testing.T) {
	if got := ExtensionFile("registers/okfcli.jsonl"); got != "registers/okfcli.schema.toml" {
		t.Errorf("ExtensionFile = %q", got)
	}
}

func TestExtensionIsReadWithoutAnEntryInOkfToml(t *testing.T) {
	ext := "[term.fields]\nowner = { type = \"string\" }\nsee = { type = \"pointer\", scope = \"register\", target_kind = [\"term\"] }\n"
	root := writeRoot(t, t.TempDir(), registerToml, map[string]string{"b/demo.schema.toml": ext})
	s, err := LoadSchema(root, "b/demo.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Findings) != 0 {
		t.Fatalf("a good extension has findings: %v", s.Findings)
	}
	owner, ok := s.Field(KindTerm, "owner")
	if !ok || owner.Type != "string" || !owner.Ext {
		t.Errorf("term.owner = %+v, %v; want the declared string field of the extension", owner, ok)
	}
	if see, _ := s.Field(KindTerm, "see"); !slices.Equal(see.TargetKind, []string{"term"}) {
		t.Errorf("term.see target kinds = %v, want [term]", see.TargetKind)
	}
	if _, ok := CoreSchema().Field(KindTerm, "owner"); ok {
		t.Error("loading an extension changed the core schema")
	}
}

func TestExtensionCannotRedefineACoreField(t *testing.T) {
	for _, ext := range []string{
		"[term.fields]\nstatus = { type = \"string\" }\n",  // redefine
		"[term.fields]\nstatus = { rename = \"state\" }\n", // rename
		"[term.fields]\nstatus = false\n",                  // remove
	} {
		report := validateWith(t, registerToml, ext, "schema")
		got := messages(report, SeverityError)
		if !strings.Contains(got, "b/demo.schema.toml | the schema extension b/demo.schema.toml: field term.status ") {
			t.Errorf("extension %q: errors = %q, want one naming term.status", ext, got)
		}
	}
	s, _ := LoadSchema(writeRoot(t, t.TempDir(), registerToml, map[string]string{"b/demo.schema.toml": "[term.fields]\nstatus = { type = \"string\" }\n"}), "b/demo.jsonl")
	if f, _ := s.Field(KindTerm, "status"); f.Type != "choice" || f.Ext {
		t.Errorf("term.status after a redefinition = %+v, want the core field", f)
	}
}

func TestExtensionFieldNameOfAnotherKindsCoreFieldIsRefused(t *testing.T) {
	got := messages(validateWith(t, registerToml, "[term.fields]\nform = { type = \"string\" }\n", "schema"), SeverityError)
	if !strings.Contains(got, "field term.form uses a name that the register already uses for a field of collection entries") {
		t.Errorf("errors = %q", got)
	}
}

func TestExtensionPointerNeedsATargetKind(t *testing.T) {
	for _, ext := range []string{
		"[term.fields]\nsee = { type = \"pointer\", scope = \"register\" }\n",
		"[term.fields]\nsee = { type = \"pointers\", target_kind = [] }\n",
		"[term.fields]\nsee = { type = \"pointer\", target_kind = [\"widget\"] }\n",
	} {
		got := messages(validateWith(t, registerToml, ext, "schema"), SeverityError)
		if !strings.Contains(got, "field term.see ") {
			t.Errorf("extension %q: errors = %q, want one naming term.see", ext, got)
		}
	}
}

func TestExtensionFaults(t *testing.T) {
	for _, c := range []struct{ ext, want string }{
		{"[term.fields]\nx = { type = \"nope\" }\n", "field term.x has the type \"nope\", which does not exist"},
		{"[term.fields]\nx = { type = \"string\", colour = 1 }\n", "field term.x has the attribute \"colour\", which does not exist"},
		{"[term.fields]\nx = { type = \"choice\" }\n", "field term.x has the type choice but lists no values"},
		{"[collection.fields]\nx = { type = \"string\", scope = \"moon\" }\n", "field collection.x has the scope \"moon\""},
		{"[term.fields]\nx = { type = \"enum\", enum_from = \"nowhere\" }\n", "field term.x is an enumeration without a valid enum_from"},
		{"[widget.fields]\nx = { type = \"string\" }\n", "table [widget] is unknown"},
		{"[term.fields]\nx = {\n", "not valid TOML"},
	} {
		got := messages(validateWith(t, registerToml, c.ext, "schema"), SeverityError)
		if !strings.Contains(got, c.want) {
			t.Errorf("extension %q: errors = %q, want %q", c.ext, got, c.want)
		}
	}
}

func TestExtensionAddsReferenceTypesButNotCoreOnes(t *testing.T) {
	s, _ := LoadSchema(writeRoot(t, t.TempDir(), registerToml, map[string]string{"b/demo.schema.toml": "[references]\ntypes = [\"decision\"]\n"}), "b/demo.jsonl")
	if f, _ := s.Field(KindTerm, "references"); !slices.Equal(f.Values, []string{"documentation", "architecture", "code", "decision"}) {
		t.Errorf("reference types = %v", f.Values)
	}
	if core, _ := CoreSchema().Field(KindTerm, "references"); len(core.Values) != 3 {
		t.Errorf("the core reference types changed: %v", core.Values)
	}
	got := messages(validateWith(t, registerToml, "[references]\ntypes = [\"code\"]\n", "schema"), SeverityError)
	if !strings.Contains(got, "lists the type \"code\", which the register already has") {
		t.Errorf("errors = %q", got)
	}
}

// A bad extension must not change what the data check reads: every declared field stays in the
// merged set, so a data line holding it is no unknown field.
func TestBadExtensionLeavesTheFieldSetOfDataValidationUnchanged(t *testing.T) {
	good := "[term.fields]\nsee = { type = \"pointer\", scope = \"register\", target_kind = [\"term\"] }\n"
	bad := "[term.fields]\nsee = { type = \"pointer\", scope = \"register\" }\nstatus = { type = \"string\" }\n"
	names := func(ext string) []string {
		s, err := LoadSchema(writeRoot(t, t.TempDir(), registerToml, map[string]string{"b/demo.schema.toml": ext}), "b/demo.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range s.Kinds[KindTerm] {
			out = append(out, f.Name)
		}
		return out
	}
	if g, b := names(good), names(bad); !slices.Equal(g, b) {
		t.Errorf("field set with a bad extension %v differs from the good one %v", b, g)
	}
	if got := messages(validateWith(t, registerToml, bad, "data"), SeverityError); got != "" {
		t.Errorf("validate data reports on the extension file: %q", got)
	}
}

func TestObsoleteKeysOfAScopeTableAreReportedOnePerKey(t *testing.T) {
	toml := registerToml + "[glossary.scopes.x]\nsources = [\"a\"]\nglobal = true\nother = 1\n[glossary.scopes.y]\nglobal = false\n"
	report := validateWith(t, toml, "", "schema")
	if got := messages(report, SeverityError); got != "" {
		t.Errorf("obsolete keys are errors: %q", got)
	}
	var keys []string
	for _, f := range report.Findings {
		if f.Severity != SeverityWarning || f.Subject != ".okf.toml" {
			t.Errorf("finding %+v: want a warning on .okf.toml", f)
		}
		keys = append(keys, strings.TrimSuffix(strings.TrimPrefix(f.Message[:strings.Index(f.Message, ", which")], ".okf.toml still has the old setting "), ""))
	}
	if want := []string{"glossary.scopes.x.sources", "glossary.scopes.x.global", "glossary.scopes.y.global"}; !slices.Equal(keys, want) {
		t.Errorf("obsolete findings for %v, want %v", keys, want)
	}
	for _, toml := range []string{
		registerToml + "[glossary]\nother = 1\n[glossary.scopes.x]\nother = 1\n",
		registerToml + "[glossary]\nsources = [\"a\"]\nglobal = true\n", // no real shape: matches nothing
	} {
		if got := validateWith(t, toml, "", "schema").Findings; len(got) != 0 {
			t.Errorf("%q gave findings: %v", toml, got)
		}
	}
}

func TestValidateRunsOnlyTheNamedCheckAndAllWithoutName(t *testing.T) {
	ext := "[term.fields]\nstatus = { type = \"string\" }\n"
	toml := registerToml + "[glossary.scopes.x]\nsources = []\n"
	if got := validateWith(t, toml, ext, "data").Findings; len(got) != 0 {
		t.Errorf("validate data ran the schema check: %v", got)
	}
	if got := validateWith(t, toml, ext, "docs").Findings; len(got) != 0 {
		t.Errorf("validate docs ran the schema check: %v", got)
	}
	all := validateWith(t, toml, ext)
	if len(all.Findings) != 2 || all.Count(SeverityError) != 1 || all.Count(SeverityWarning) != 1 {
		t.Errorf("validate without name = %v, want the schema error and the obsolete warning", all.Findings)
	}
	for _, f := range all.Findings {
		if f.Check != "schema" {
			t.Errorf("finding %+v: Check is not stamped", f)
		}
	}
}

func TestValidateWithoutRegisterChecksTheOkfTomlAndNotes(t *testing.T) {
	report := validateWith(t, "[glossary.scopes.x]\nglobal = true\n", "", "schema")
	if len(report.Findings) != 1 || !slices.Contains(report.Notes, NoRegisterNote) {
		t.Errorf("findings %v, notes %v", report.Findings, report.Notes)
	}
}
