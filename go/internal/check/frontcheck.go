package check

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// The frontmatter and concept-set rules (§3.2, §4, §4.1, §8.1): what a file is, and whether its block
// and its basic keys read as the spec says.

// specKeys are the keys of the spec key set (§4, §5, §10); any other key of a concept needs the `x-`
// prefix (§4.1). `timestamp` is the key that bundles of spec 0.2 used for the update time.
var specKeys = map[string]bool{
	"type": true, "title": true, "description": true, "resource": true, "tags": true, "sources": true,
	"usage_window": true, "generated": true, "verified": true, "status": true, "superseded_by": true,
	"stale_after": true, "runtime": true, "parameters": true, "computation": true, "executor": true,
	"attester": true, "timestamp": true,
}

// textValue reports a scalar that reads as a string for a reader that keeps YAML timestamps as text
// (validate.py does): a string, or an unquoted date or date-time.
func textValue(n *yaml.Node) bool {
	n = frontmatter.Deref(n)
	return isPyStr(n) || frontmatter.Tag(n) == "!!timestamp"
}

// isBundleRootIndex reports the index.md at the root of its bundle.
func (c *fileCtx) isBundleRootIndex() bool {
	return c.info.Known && c.fn == "index.md" && filepath.Dir(c.ap) == c.bundleRoot
}

// checkFrontmatterParseable (§4): a block that does not parse as a YAML mapping, or is not closed. A
// repeated key has its own rule.
func checkFrontmatterParseable(c *fileCtx) []string {
	if c.isReserved && !c.isBundleRootIndex() || c.fmError == "" || c.dupKey != "" {
		return nil
	}
	return []string{"frontmatter does not parse as a YAML mapping: " + c.fmError}
}

// checkDuplicateKey (§4): a key must not repeat within a mapping of the block.
func checkDuplicateKey(c *fileCtx) []string {
	if c.isReserved && !c.isBundleRootIndex() || c.dupKey == "" {
		return nil
	}
	return []string{fmt.Sprintf("frontmatter repeats the key %s; keys must be unique", pytext.ReprStr(c.dupKey))}
}

// localConceptExempt is the names the local profile does not hold to the concept test: a README.md
// and an index-map.md are documents of the catalogue, not concepts.
func localConceptExempt(c *fileCtx) bool {
	if !c.info.LocalProfile {
		return false
	}
	name := pytext.Lower(c.fn)
	return name == "readme.md" || name == "index-map.md"
}

// checkNotConcept (§3.2): a non-reserved .md file without frontmatter or without a non-empty `type` is
// no concept; the other concept rules skip it.
func checkNotConcept(c *fileCtx) []string {
	if c.isReserved || c.fmError != "" || c.isConcept || localConceptExempt(c) {
		return nil
	}
	if !c.hasFM {
		return []string{"not a concept: the file has no frontmatter"}
	}
	return []string{"not a concept: the frontmatter has no non-empty `type`"}
}

// pyTypeName is the name of the type Python loads a YAML node as.
func pyTypeName(n *yaml.Node) string {
	n = frontmatter.Deref(n)
	switch n.Kind {
	case yaml.SequenceNode:
		return "list"
	case yaml.MappingNode:
		return "dict"
	}
	switch n.ShortTag() {
	case "!!int":
		return "int"
	case "!!float":
		return "float"
	case "!!bool":
		return "bool"
	case "!!binary":
		return "bytes"
	}
	return "str"
}

// checkStringValue (§4, §8.1): `type`, `title`, `description` and `status` of a concept, and
// `okf_version` of the bundle-root index.md, are strings; an unquoted `0.3` or `yes` is not.
func checkStringValue(c *fileCtx) []string {
	var keys []string
	switch {
	case c.isConcept:
		keys = []string{"type", "title", "description", "status"}
	case c.isBundleRootIndex() && c.hasFM:
		keys = []string{"okf_version"}
	}
	var out []string
	for _, k := range keys {
		v := frontmatter.Lookup(c.fm, k)
		if frontmatter.IsNull(v) || textValue(v) || k == "okf_version" && spec.Absent(v) {
			continue
		}
		out = append(out, fmt.Sprintf("quote `%s`: it parses as %s, not a string", k, pyTypeName(v)))
	}
	return out
}

// checkTagsList (§4.1, §11.2): `tags` is a YAML list. A string is one tag, so a comma in it is no
// separator.
func checkTagsList(c *fileCtx) []string {
	tags := frontmatter.Lookup(c.fm, "tags")
	switch {
	case tags == nil || frontmatter.IsNull(tags) || frontmatter.IsSeq(tags):
		return nil
	case textValue(tags):
		text := frontmatter.ScalarText(tags)
		if pytext.Strip(text) == "" {
			return nil
		}
		msg := "write `tags` as a YAML list"
		if strings.Contains(text, ",") {
			msg += "; consumers read it as the single tag " + pytext.ReprStr(text)
		}
		return []string{msg}
	}
	return []string{"write `tags` as a YAML list of strings"}
}

// checkExtensionPrefix (§4.1): a key outside the spec key set carries the `x-` prefix. One info
// finding lists them; a catalogue that registers its own keys can suppress the rule.
func checkExtensionPrefix(c *fileCtx) []string {
	var unknown []string
	for _, p := range frontmatter.Items(c.fm) {
		k := frontmatter.ScalarText(p.Key)
		if !specKeys[k] && !strings.HasPrefix(k, "x-") {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	slices.Sort(unknown)
	return []string{"extension keys without the `x-` prefix: " + strings.Join(unknown, ", ")}
}
