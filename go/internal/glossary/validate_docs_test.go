package glossary

import (
	"strings"
	"testing"
)

// docsRoot is a root with the shelf register and the given documents.
func docsRoot(t *testing.T, register string, docs map[string]string) string {
	t.Helper()
	files := map[string]string{"b/demo.jsonl": register}
	for name, text := range docs {
		files[name] = text
	}
	return writeRoot(t, t.TempDir(), registerToml, files)
}

func blockOf(t *testing.T, register, id string) string {
	t.Helper()
	reg, err := Read("demo", []byte(register))
	if err != nil {
		t.Fatal(err)
	}
	reg.Declared = true
	return "<!-- okf:glossary " + reg.HandleOf(reg.ByID(id)[0]) + " -->\n" + (&Set{Own: reg}).Render(reg.ByID(id)[0]).Text + closeMark + "\n"
}

func validateDocs(t *testing.T, root string) *Report {
	t.Helper()
	report, err := Validate(root, "docs")
	if err != nil {
		t.Fatal(err)
	}
	return withFixes(t, report)
}

func TestValidateDocsAcceptsABlockThatEqualsTheRender(t *testing.T) {
	root := docsRoot(t, shelf, map[string]string{"a.md": "# A\n\n" + blockOf(t, shelf, "1c01"), "sub/b.md": "plain\n"})
	if r := validateDocs(t, root); len(r.Findings) != 0 || len(r.Notes) != 0 {
		t.Errorf("findings %v, notes %v", r.Findings, r.Notes)
	}
}

func TestValidateDocsReportsAnUnresolvableHandleWithDocumentAndHandle(t *testing.T) {
	root := docsRoot(t, shelf, map[string]string{
		"a.md": "<!-- okf:glossary demo.col.nowhere -->\nx\n" + closeMark + "\n",
		"b.md": "<!-- okf:glossary demo.trm.gate -->\nx\n" + closeMark + "\n",
	})
	got := messages(validateDocs(t, root), SeverityError)
	want := "a.md | the glossary block demo.col.nowhere names no collection of the register (a.md, line 1)\n" +
		"b.md | the glossary block demo.trm.gate names a term, but a block shows a collection (b.md, line 1)"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestValidateDocsReportsAnAmbiguousHandle(t *testing.T) {
	twin := shelf + `{"id": "1c09", "kind": "collection", "name": "Entrances", "summary": "Twin.", "members": [], "form": "list"}
`
	root := docsRoot(t, twin, map[string]string{"a.md": "<!-- okf:glossary demo.col.entrances -->\nx\n" + closeMark + "\n"})
	if got := messages(validateDocs(t, root), SeverityError); got != `a.md | the glossary block demo.col.entrances matches more than one entry of the register (a.md, line 1)` {
		t.Errorf("got %q", got)
	}
}

func TestValidateDocsAcceptsACRLFBlockThatEqualsItsRender(t *testing.T) {
	doc := strings.ReplaceAll("# A\n\n"+blockOf(t, shelf, "1c01"), "\n", "\r\n")
	if r := validateDocs(t, docsRoot(t, shelf, map[string]string{"a.md": doc})); len(r.Findings) != 0 {
		t.Errorf("findings %v", r.Findings)
	}
}

func TestValidateDocsReportsADamagedMarker(t *testing.T) {
	root := docsRoot(t, shelf, map[string]string{"a.md": "text\n" + closeMark + "\n"})
	if got := messages(validateDocs(t, root), SeverityError); !strings.HasSuffix(got, "(a.md, line 2)") {
		t.Errorf("got %q", got)
	}
}

func TestValidateDocsReportsAStaleBlockAndARenamedTerm(t *testing.T) {
	stale := "<!-- okf:glossary demo.col.entrances -->\nhand edit\n" + closeMark + "\n"
	renamed := strings.Replace(shelf, `"name": "Gate"`, `"name": "Portcullis"`, 1)
	root := docsRoot(t, renamed, map[string]string{"a.md": "x\n" + stale, "b.md": blockOf(t, shelf, "1c01")})
	got := messages(validateDocs(t, root), SeverityError)
	want := "a.md | the glossary block for collection demo.col.entrances no longer matches the register (a.md, line 2)\n" +
		"b.md | the glossary block for collection demo.col.entrances no longer matches the register (b.md, line 1)"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestValidateDocsWarnsOncePerBlockForLanguageFallbackAndSparesNeutralTerms(t *testing.T) {
	doc := map[string]string{"a.md": blockOf(t, shelf, "1c03") + "\n" + blockOf(t, shelf, "1c03")}
	r := validateDocs(t, docsRoot(t, shelf, doc))
	if got := messages(r, SeverityError); got != "" {
		t.Errorf("errors: %s", got)
	}
	if n := r.Count(SeverityWarning); n != 2 {
		t.Fatalf("one warning per block, got %d: %v", n, r.Findings)
	}
	if m := r.Findings[0].Message; !strings.Contains(m, `but 3 terms have no alias in that language and appear in the language of the register: bolt, Door, Latch`) {
		t.Errorf("message %q", m)
	}
	neutral := strings.Replace(shelf, `"name": "Door",`, `"name": "Door", "language_neutral": true,`, 1)
	r = validateDocs(t, docsRoot(t, neutral, map[string]string{"a.md": blockOf(t, neutral, "1c03")}))
	if m := r.Findings[0].Message; len(r.Findings) != 1 || !strings.Contains(m, "but 2 terms have no alias in that language and appear in the language of the register: bolt, Latch") {
		t.Errorf("a neutral term is left out: %v", r.Findings)
	}
}

func TestValidateDocsSkipsABlockOfAnUnavailableRegisterWithANote(t *testing.T) {
	far := shelf + `{"id": "2e01", "kind": "termref", "target": "gone.trm.shared#9d01", "reach": "term"}
{"id": "1c05", "kind": "collection", "name": "Far", "summary": "F.", "members": ["2e01", "0a04"], "form": "list"}
`
	root := docsRoot(t, far, map[string]string{"a.md": "<!-- okf:glossary demo.col.far -->\nstale\n" + closeMark + "\n"})
	r := validateDocs(t, root)
	if len(r.Findings) != 0 || len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "the glossary block demo.col.far (a.md, line 1) was not checked: it needs register 'gone'") {
		t.Errorf("findings %v, notes %v", r.Findings, r.Notes)
	}
}

func TestValidateDocsLeavesFencedMarkersAndNonMarkdownAlone(t *testing.T) {
	root := docsRoot(t, shelf, map[string]string{
		"a.md":    "```\n<!-- okf:glossary demo.col.nowhere -->\n```\n",
		"b.txt":   "<!-- okf:glossary demo.col.nowhere -->\n",
		"c/d.mdx": "<!-- okf:glossary demo.col.nowhere -->\n",
	})
	if r := validateDocs(t, root); len(r.Findings) != 0 {
		t.Errorf("findings %v", r.Findings)
	}
}
