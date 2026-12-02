package spec

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
)

// PathField is one value of the frontmatter that is a path (§6.2). Label names it in a message
// (`sources[1].resource`), KeyPath is where it stands in the mapping (`sources`, `1`, `resource`).
type PathField struct {
	Label   string
	KeyPath []string
	Value   *yaml.Node
}

var spdxRE = regexp.MustCompile(`^[A-Za-z0-9.+-]+( (AND|OR|WITH) [A-Za-z0-9.+-]+)*$`)

// attestedComputation is the `type` whose `computation`, `executor` and `attester` are paths (§10.2).
const attestedComputation = "Attested Computation"

// PathFields are the path fields of a frontmatter mapping, in this order: `resource`,
// `superseded_by`, the `resource` of each usable `sources` entry (a mapping with a non-empty
// `resource` that holds no whitespace: a scope descriptor is no path), for an Attested Computation
// `computation`, `executor.resource` and `attester.resource`, and, with rootIndex, `license` when it
// is a string that is no SPDX expression (§8.1: then it is a path to a license file). Only a field
// whose value is a string (text, for a reader that keeps dates as text) is listed; a blank one says
// nothing.
func PathFields(fm *yaml.Node, rootIndex bool) []PathField {
	var out []PathField
	add := func(label string, value *yaml.Node, path ...string) {
		if tag := frontmatter.Tag(value); !Absent(value) && (tag == "!!str" || tag == "!!timestamp") {
			out = append(out, PathField{label, path, frontmatter.Deref(value)})
		}
	}
	add("resource", frontmatter.Lookup(fm, "resource"), "resource")
	add("superseded_by", frontmatter.Lookup(fm, "superseded_by"), "superseded_by")
	for i, e := range AsList(frontmatter.Lookup(fm, "sources")) {
		r := frontmatter.Lookup(e, "resource")
		if !frontmatter.IsMap(e) || Absent(r) || strings.ContainsFunc(frontmatter.ScalarText(r), unicode.IsSpace) {
			continue
		}
		add(fmt.Sprintf("sources[%d].resource", i), r, "sources", fmt.Sprint(i), "resource")
	}
	if frontmatter.ScalarText(frontmatter.Lookup(fm, "type")) == attestedComputation {
		add("computation", frontmatter.Lookup(fm, "computation"), "computation")
		for _, key := range []string{"executor", "attester"} {
			if v := frontmatter.Lookup(fm, key); frontmatter.IsMap(v) {
				add(key+".resource", frontmatter.Lookup(v, "resource"), key, "resource")
			}
		}
	}
	if rootIndex {
		if license := frontmatter.Lookup(fm, "license"); !Absent(license) && !spdxRE.MatchString(frontmatter.ScalarText(license)) {
			add("license", license, "license")
		}
	}
	return out
}
