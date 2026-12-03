package check

import (
	"fmt"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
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

// checkDrift (OKF §5.2 with D45): the body changed in a commit after `generated.at` that did not
// touch `generated.at` itself, so the provenance may no longer describe the body. A file of a published
// copy or an external bundle is not measured: its history is the copy time, not the authoring (D94).
// Nothing is written.
func checkDrift(c *fileCtx) ([]string, error) {
	if !c.hasFM {
		return nil, nil
	}
	if _, readOnly := c.run.layout.ReadOnly(c.ap); readOnly {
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
