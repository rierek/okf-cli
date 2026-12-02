package check

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// The provenance rules (§5.1): the `sources` list, the footnotes that cite it and the usage windows.
// `sources` is read as a list of one item when it is a single mapping (§11.2).

// checkSourceResource (§5.1): every `sources` entry is a mapping with a non-empty `resource`; the
// consumers ignore an entry that is not.
func checkSourceResource(c *fileCtx) []string {
	var out []string
	for i, e := range spec.AsList(frontmatter.Lookup(c.fm, "sources")) {
		if !frontmatter.IsMap(e) || spec.Absent(frontmatter.Lookup(e, "resource")) {
			out = append(out, fmt.Sprintf("`sources[%d]` needs a `resource`; consumers ignore it", i))
		}
	}
	return out
}

// sourceIDs are the ids of the usable `sources` entries (§5.1), as text, with the labels of the entries
// that repeat an id.
func sourceIDs(fm *yaml.Node) (ids map[string]bool, repeated []string) {
	ids = map[string]bool{}
	entries, labels := sourceEntries(fm)
	for i, e := range entries {
		id := frontmatter.Lookup(e, "id")
		if spec.Absent(id) {
			continue
		}
		text := frontmatter.ScalarText(id)
		if ids[text] {
			repeated = append(repeated, fmt.Sprintf("`%s.id` %s is not unique", labels[i], pytext.ReprStr(text)))
		}
		ids[text] = true
	}
	return ids, repeated
}

// checkSourceID (§5.1): the `id` of a `sources` entry is unique within the concept.
func checkSourceID(c *fileCtx) []string {
	_, repeated := sourceIDs(c.fm)
	return repeated
}

var (
	footnoteRE      = regexp.MustCompile(`\[\^([^\]\s]+)\]`)
	proseCodeSpanRE = regexp.MustCompile("`[^`]*`")
)

// proseLines are the lines of a body outside fenced and indented code, with their inline code spans
// removed.
func proseLines(body string) []string {
	var out []string
	fence := ""
	for _, line := range pytext.SplitLines(body, false) {
		stripped := strings.TrimLeft(line, " \t\n\v\f\r")
		switch {
		case fence == "" && (strings.HasPrefix(stripped, "```") || strings.HasPrefix(stripped, "~~~")):
			fence = stripped[:3]
		case fence != "":
			if strings.HasPrefix(stripped, fence) {
				fence = ""
			}
		case strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t"):
		default:
			out = append(out, proseCodeSpanRE.ReplaceAllString(line, ""))
		}
	}
	return out
}

// checkFootnote (§5.1): a footnote the prose cites has a `sources` entry with that id, reported once
// per label.
func checkFootnote(c *fileCtx) []string {
	ids, _ := sourceIDs(c.fm)
	var out []string
	reported := map[string]bool{}
	for _, line := range proseLines(c.body) {
		for _, m := range footnoteRE.FindAllStringSubmatch(line, -1) {
			if label := m[1]; !ids[label] && !reported[label] {
				reported[label] = true
				out = append(out, fmt.Sprintf("footnote [^%s] has no `sources` entry with that id", label))
			}
		}
	}
	return out
}

// checkUsageCount (§5.1): a `usage_count` needs a `usage_window` that gives its period, on the entry
// or on the concept.
func checkUsageCount(c *fileCtx) []string {
	if !spec.Absent(frontmatter.Lookup(c.fm, "usage_window")) {
		return nil
	}
	var out []string
	entries, labels := sourceEntries(c.fm)
	for i, e := range entries {
		if !spec.Absent(frontmatter.Lookup(e, "usage_count")) && spec.Absent(frontmatter.Lookup(e, "usage_window")) {
			out = append(out, fmt.Sprintf("`%s.usage_count` needs a `usage_window` that gives its period", labels[i]))
		}
	}
	return out
}

// checkUsageWindow (§5.1): a shared or per-entry `usage_window` is a mapping with a non-empty `from`
// and `to`.
func checkUsageWindow(c *fileCtx) []string {
	bad := func(w *yaml.Node) bool {
		return !frontmatter.IsMap(w) || spec.Absent(frontmatter.Lookup(w, "from")) || spec.Absent(frontmatter.Lookup(w, "to"))
	}
	var out []string
	if w := frontmatter.Lookup(c.fm, "usage_window"); !spec.Absent(w) && bad(w) {
		out = append(out, "`usage_window` is a `{ from, to }` mapping of timestamps")
	}
	entries, labels := sourceEntries(c.fm)
	for i, e := range entries {
		if w := frontmatter.Lookup(e, "usage_window"); !spec.Absent(w) && bad(w) {
			out = append(out, fmt.Sprintf("`%s.usage_window` is a `{ from, to }` mapping of timestamps", labels[i]))
		}
	}
	return out
}
