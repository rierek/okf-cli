package check

import (
	"fmt"
	"regexp"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// The Attested Computation rules (§10): a concept of `type: Attested Computation` names its runtime,
// carries its computation once, describes its parameters and names who executes and attests it. No
// other type is checked for these fields.

// computationType is the `type` whose fields these rules read (§10).
const computationType = "Attested Computation"

var headingRE = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)

// isComputation reports a concept of the Attested Computation type.
func isComputation(c *fileCtx) bool {
	return frontmatter.ScalarText(frontmatter.Lookup(c.fm, "type")) == computationType
}

// computationFences counts the fenced code blocks of the Computation section of a body (§10.3): the
// section starts at a heading named Computation at any ATX level and ends at the next heading of the
// same or a higher level.
func computationFences(body string) int {
	level, count, fence := 0, 0, ""
	for _, line := range pytext.SplitLines(body, false) {
		stripped := strings.TrimLeft(line, " \t\n\v\f\r")
		if fence != "" {
			if strings.HasPrefix(stripped, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(stripped, "```") || strings.HasPrefix(stripped, "~~~") {
			fence = stripped[:3]
			if level != 0 {
				count++
			}
			continue
		}
		if m := headingRE.FindStringSubmatch(line); m != nil {
			depth := len(m[1])
			if level != 0 && depth <= level {
				break
			}
			if level == 0 && pytext.Lower(pytext.Strip(m[2])) == "computation" {
				level = depth
			}
		}
	}
	return count
}

// checkRuntime (§10.2): an Attested Computation names its `runtime`.
func checkRuntime(c *fileCtx) []string {
	if !isComputation(c) || !spec.Absent(frontmatter.Lookup(c.fm, "runtime")) {
		return nil
	}
	return []string{"an `" + computationType + "` needs `runtime`"}
}

// checkComputationBlock (§10.3): the computation is the `computation` field or the one fenced block of
// the Computation section, not both and not neither.
func checkComputationBlock(c *fileCtx) []string {
	if !isComputation(c) {
		return nil
	}
	fences := computationFences(c.body)
	switch field := !spec.Absent(frontmatter.Lookup(c.fm, "computation")); {
	case field && fences > 0:
		return []string{"with a `computation` field, do not also put a fenced block in the Computation section"}
	case !field && fences == 0:
		return []string{"no computation: no `computation` field and no fenced block in a Computation section, so the concept is not attestable"}
	}
	return nil
}

// checkSingleBlock (§10.3): without a `computation` field the Computation section holds exactly one
// fenced block; consumers use the first.
func checkSingleBlock(c *fileCtx) []string {
	if !isComputation(c) || !spec.Absent(frontmatter.Lookup(c.fm, "computation")) {
		return nil
	}
	if n := computationFences(c.body); n > 1 {
		return []string{fmt.Sprintf("put exactly one fenced block in the Computation section; consumers use the first of %d", n)}
	}
	return nil
}

// checkParameters (§10.2): every `parameters` entry is a mapping with a `name` and a `type`.
func checkParameters(c *fileCtx) []string {
	if !isComputation(c) {
		return nil
	}
	var out []string
	for i, e := range spec.AsList(frontmatter.Lookup(c.fm, "parameters")) {
		if !frontmatter.IsMap(e) || spec.Absent(frontmatter.Lookup(e, "name")) || spec.Absent(frontmatter.Lookup(e, "type")) {
			out = append(out, fmt.Sprintf("`parameters[%d]` needs `name` and `type`", i))
		}
	}
	return out
}

// checkContract (§10.2): `executor` and `attester` are mappings with a `resource`, and the
// `executor.receipt` lists the fields a run returns.
func checkContract(c *fileCtx) []string {
	if !isComputation(c) {
		return nil
	}
	var out []string
	for _, key := range []string{"executor", "attester"} {
		v := frontmatter.Lookup(c.fm, key)
		switch {
		case spec.Absent(v):
		case !frontmatter.IsMap(v) || spec.Absent(frontmatter.Lookup(v, "resource")):
			out = append(out, fmt.Sprintf("`%s` is a mapping with a `resource` field", key))
		case key == "executor" && !frontmatter.IsSeq(frontmatter.Lookup(v, "receipt")):
			out = append(out, "`executor.receipt` lists the fields that a run returns")
		}
	}
	return out
}

// checkAttester (§10.2): information that without an `attester` no value of the computation can be
// shown as attested.
func checkAttester(c *fileCtx) []string {
	if !isComputation(c) || !spec.Absent(frontmatter.Lookup(c.fm, "attester")) {
		return nil
	}
	return []string{"without an `attester`, consumers cannot show values from this computation as attested"}
}
