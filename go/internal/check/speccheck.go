package check

import (
	"fmt"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// The 11 OKF concept-field rules (Python okf.spec_check). Each is registered with conceptRule: the
// engine runs it on non-reserved files of every bundle. Each reads the frontmatter mapping of the
// file context and returns messages.

var statuses = []string{"draft", "stable", "deprecated"}

// isPyStr reports whether Python loads n as a str: a string scalar without an explicit `!!str` tag
// (ruamel keeps a TaggedScalar for that). It is the predicate of the spec package, which keeps
// it private.
func isPyStr(n *yaml.Node) bool {
	n = frontmatter.Deref(n)
	return frontmatter.IsString(n) && n.Style&yaml.TaggedStyle == 0
}

// sourcesOf is the `sources` value when it is a list, else nothing (the shape rule reports the rest).
func sourcesOf(c *fileCtx) []*yaml.Node {
	if !c.hasFM {
		return nil
	}
	return frontmatter.Elems(frontmatter.Lookup(c.fm, "sources"))
}

func windowOK(window *yaml.Node) bool {
	return frontmatter.IsMap(window) && frontmatter.Has(window, "from") && frontmatter.Has(window, "to")
}

// checkSourcesShape (OKF §5.1): `sources` is a list of mappings.
func checkSourcesShape(c *fileCtx) []string {
	if !c.hasFM || !frontmatter.Has(c.fm, "sources") {
		return nil
	}
	sources := frontmatter.Lookup(c.fm, "sources")
	if !frontmatter.IsSeq(sources) {
		return []string{"`sources` is not a list of mappings"}
	}
	var out []string
	for i, entry := range frontmatter.Elems(sources) {
		if !frontmatter.IsMap(entry) {
			out = append(out, fmt.Sprintf("`sources[%d]` is not a mapping", i))
		}
	}
	return out
}

// checkSourceResource (OKF §5.1): every `sources` entry has a non-empty `resource`, the field the
// spec marks REQUIRED.
func checkSourceResource(c *fileCtx) []string {
	var out []string
	for i, entry := range sourcesOf(c) {
		if !frontmatter.IsMap(entry) {
			continue
		}
		resource := frontmatter.Lookup(entry, "resource")
		if !(isPyStr(resource) && pytext.Strip(frontmatter.ScalarText(resource)) != "") {
			out = append(out, fmt.Sprintf("`sources[%d]` has no non-empty `resource`", i))
		}
	}
	return out
}

// checkUsageWindow (OKF §5.1): a shared or per-entry `usage_window` is a mapping with `from` and `to`.
func checkUsageWindow(c *fileCtx) []string {
	if !c.hasFM {
		return nil
	}
	var out []string
	if frontmatter.Has(c.fm, "usage_window") && !windowOK(frontmatter.Lookup(c.fm, "usage_window")) {
		out = append(out, "`usage_window` is not a mapping with `from` and `to`")
	}
	for i, entry := range sourcesOf(c) {
		if frontmatter.IsMap(entry) && frontmatter.Has(entry, "usage_window") &&
			!windowOK(frontmatter.Lookup(entry, "usage_window")) {
			out = append(out, fmt.Sprintf("`sources[%d].usage_window` is not a mapping with `from` and `to`", i))
		}
	}
	return out
}

// computationType is the `type` whose `runtime` is required (OKF §10.2).
const computationType = "Attested Computation"

// checkRuntime (OKF §10.2): an Attested Computation names its `runtime`; no other field of the type
// is required.
func checkRuntime(c *fileCtx) []string {
	if !c.hasFM || typeOf(c) != computationType || !spec.Absent(frontmatter.Lookup(c.fm, "runtime")) {
		return nil
	}
	return []string{"`" + computationType + "` has no non-empty `runtime`"}
}

// checkDrift (OKF §5.2 with D45): the body changed in a commit after `generated.at` that did not
// touch `generated.at` itself, so the provenance may no longer describe the body. Nothing is written.
func checkDrift(c *fileCtx) ([]string, error) {
	if !c.hasFM {
		return nil, nil
	}
	generated := frontmatter.Lookup(c.fm, "generated")
	if !frontmatter.IsMap(generated) {
		return nil, nil
	}
	at, ok := spec.ParseTimestamp(frontmatter.Lookup(generated, "at"))
	if !ok {
		return nil, nil // no generated.at, or one the Format rule reports: nothing to compare
	}
	commit, err := c.run.history.LastBodyCommit(c.ap, true)
	if err != nil || commit == nil || !commit.Time.After(at) {
		return nil, err
	}
	return []string{fmt.Sprintf("body changed on %s without a new `generated.at` (%s)",
		spec.Isoformat(commit.Time), frontmatter.ScalarText(frontmatter.Lookup(generated, "at")))}, nil
}
