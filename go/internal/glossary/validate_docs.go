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
	add := func(line int, severity Severity, problem, fix string) {
		all = append(all, found{line, Finding{Severity: severity, Subject: doc.rel, Message: fmt.Sprintf("%s (%s, line %d)", problem, doc.rel, line), Fix: fix}})
	}
	blocks, problems := ScanBlocks(doc.text)
	for _, p := range problems {
		add(p.Line, SeverityError, p.Plain, p.Fix)
	}
	for _, b := range blocks {
		ev := s.evalBlock(doc.text, b)
		switch ev.Status {
		case BlockError:
			add(b.Line, SeverityError, ev.Problem.Plain, ev.Problem.Fix)
			continue
		case BlockSkipped:
			missing := registers(ev.Rendered.Missing)
			e.Note(fmt.Sprintf("the glossary block %s (%s, line %d) was not checked: it needs %s, which is not available on this host\n  fix: make %s available on this host, then run okf glossary validate docs again", b.Handle, doc.rel, b.Line, missing, missing))
			continue
		case BlockUpdated:
			add(b.Line, SeverityError, fmt.Sprintf("the glossary block for %s %s no longer matches the register", kindWords([]Kind{ev.Col.Kind}), b.Handle), "run okf glossary update to rewrite the block")
		}
		if fb := ev.Rendered.Fallback; len(fb) > 0 {
			add(b.Line, SeverityWarning, fmt.Sprintf("the glossary block for %s %s shows names in %q, but %d terms have no alias in that language and appear in the language of the register: %s",
				kindWords([]Kind{ev.Col.Kind}), b.Handle, ev.Col.NamesLang, len(fb), strings.Join(fb, ", ")),
				fmt.Sprintf("add a %q alias to those terms, or change the language of the names of the collection", ev.Col.NamesLang))
		}
	}
	slices.SortStableFunc(all, func(a, b found) int { return a.line - b.line })
	findings := make([]Finding, len(all))
	for i, f := range all {
		findings[i] = f.Finding
	}
	return findings
}
