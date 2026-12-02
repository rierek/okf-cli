package glossary

import (
	"fmt"
	"slices"
	"strings"
)

func init() { RegisterCheck("docs", checkDocs) }

// checkDocs is `validate docs`: every glossary block of the Markdown documents of the root is
// compared with the current render of its collection, markers are resolved as `update` does. A
// block of a collection that needs a register the host lacks is skipped with a note. Nothing is
// written.
func checkDocs(e *Env) ([]Finding, error) {
	set, err := OpenAll(e.Root)
	if err != nil {
		return nil, err
	}
	if !set.Own.Declared { // Validate has noted it; every marker would fail for that alone
		return nil, nil
	}
	for _, n := range slices.Concat(set.Own.Notes, set.Notes) {
		e.Note(n)
	}
	docs, err := marked(e.Root)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, doc := range docs {
		findings = append(findings, set.checkDoc(e, doc)...)
	}
	return findings, nil
}

// checkDoc is the findings of one document, in line order.
func (s *Set) checkDoc(e *Env, doc document) []Finding {
	type found struct {
		line int
		Finding
	}
	var all []found
	add := func(line int, severity Severity, format string, a ...any) {
		all = append(all, found{line, Finding{Severity: severity, Subject: doc.rel, Message: fmt.Sprintf("line %d: ", line) + fmt.Sprintf(format, a...)}})
	}
	blocks, problems := ScanBlocks(doc.text)
	for _, p := range problems {
		add(p.Line, SeverityError, "%s", p.Message)
	}
	for _, b := range blocks {
		col, problem := s.Own.markerCollection(b.Handle)
		if problem != "" {
			add(b.Line, SeverityError, "%s", problem)
			continue
		}
		rendered := s.Render(col)
		if len(rendered.Missing) > 0 {
			e.Note(fmt.Sprintf("%s: line %d: block %s skipped: needs %s, not available on this host", doc.rel, b.Line, b.Handle, registers(rendered.Missing)))
			continue
		}
		if strings.ReplaceAll(rendered.Text, "\n", b.EOL) != b.Content(doc.text) {
			add(b.Line, SeverityError, "block %s is out of date; run `okf glossary update`", b.Handle)
		}
		if len(rendered.Fallback) > 0 {
			add(b.Line, SeverityWarning, "block %s shows names in %q; no %[2]q alias for %d terms, shown in the language of the register: %s",
				b.Handle, col.NamesLang, len(rendered.Fallback), strings.Join(rendered.Fallback, ", "))
		}
	}
	slices.SortStableFunc(all, func(a, b found) int { return a.line - b.line })
	findings := make([]Finding, len(all))
	for i, f := range all {
		findings[i] = f.Finding
	}
	return findings
}
