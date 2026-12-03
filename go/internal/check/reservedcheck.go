package check

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// The reserved-file rules (§8, §8.1, §9): index.md carries frontmatter only at the bundle root, log.md
// never, and a log groups its entries under date headings, newest first.

// logDateRE is the date of a log heading. validate.py's `\d` takes the digits of every Unicode script;
// the ASCII digits are what §9 means.
var logDateRE = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// opensFrontmatter reports a text whose first line is a `---` fence.
func (c *fileCtx) opensFrontmatter() bool {
	doc := frontmatter.Read(c.text)
	return doc.Head != "" || doc.Unclosed
}

// checkIndexFrontmatter (§8): an index.md below the bundle root has no frontmatter.
func checkIndexFrontmatter(c *fileCtx) []string {
	if !c.info.Known || c.fn != "index.md" || c.isBundleRootIndex() || !c.opensFrontmatter() {
		return nil
	}
	return []string{"an index.md below the bundle root must have no frontmatter"}
}

// checkLogFrontmatter (§9): a log.md has no frontmatter.
func checkLogFrontmatter(c *fileCtx) []string {
	if c.fn != "log.md" || !c.opensFrontmatter() {
		return nil
	}
	return []string{"log.md must have no frontmatter"}
}

// logHeadings are the `## ` headings of a log text with their stripped text.
func logHeadings(text string) (headings []string) {
	for _, line := range pytext.SplitLines(text, false) {
		if rest, ok := strings.CutPrefix(line, "## "); ok {
			headings = append(headings, pytext.Strip(rest))
		}
	}
	return headings
}

// checkLogHeading (§9): every `## ` heading of a log.md is a YYYY-MM-DD date.
func checkLogHeading(c *fileCtx) []string {
	if c.fn != "log.md" {
		return nil
	}
	var out []string
	for _, h := range logHeadings(c.text) {
		if !logDateRE.MatchString(h) {
			out = append(out, fmt.Sprintf("a log.md date heading must be YYYY-MM-DD; found %s", pytext.ReprStr(h)))
		}
	}
	return out
}

// checkLogOrder (§9): the date headings of a log.md run newest first.
func checkLogOrder(c *fileCtx) []string {
	if c.fn != "log.md" {
		return nil
	}
	var out []string
	var newer string
	for _, h := range logHeadings(c.text) {
		if !logDateRE.MatchString(h) {
			continue
		}
		if newer != "" && h > newer {
			out = append(out, fmt.Sprintf("log.md puts the newest date first; %s follows %s", h, newer))
		}
		newer = h
	}
	return out
}

// checkRootIndex (§8.1): a bundle has a root index.md with frontmatter that declares okf_version.
// A root index.md that does not read is the business of the frontmatter rules.
func checkRootIndex(b *bundleCtx) ([]pathMessage, error) {
	if b.bundle == catalogue.CtxDir || !b.info.Known {
		return nil, nil
	}
	rel := func(p string) string {
		if r, err := filepath.Rel(b.root, p); err == nil {
			return filepath.ToSlash(r)
		}
		return p
	}
	hint := fmt.Sprintf(`okf_version: "%s"`, spec.CurrentVersion)
	index := catalogue.Join(b.bundleRoot, "index.md")
	if !catalogue.RealFS.IsFile(index) {
		return []pathMessage{{rel(b.bundleRoot), "add a bundle-root index.md with " + hint}}, nil
	}
	text, err := catalogue.ReadFile(index)
	if err != nil {
		return nil, err
	}
	doc := frontmatter.Read(text)
	switch {
	case doc.Head == "" && !doc.Unclosed:
		return []pathMessage{{rel(index), "give the root index.md frontmatter with " + hint}}, nil
	case doc.Root != nil && spec.Absent(frontmatter.Lookup(doc.Root, "okf_version")):
		return []pathMessage{{rel(index), "add " + hint + " to the root index.md"}}, nil
	}
	return nil, nil
}
