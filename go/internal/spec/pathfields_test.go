package spec

import (
	"slices"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
)

func labels(fields []PathField) []string {
	var out []string
	for _, f := range fields {
		out = append(out, f.Label)
	}
	return out
}

func TestPathFields(t *testing.T) {
	const all = `type: Attested Computation
resource: a.md
superseded_by: b.md
sources:
  - resource: c.md
  - resource: scope descriptor with spaces
  - resource: d.md
  - title: no resource
  - resource: https://example.org/x
computation: e.md
executor: {resource: f.md, receipt: [x]}
attester: {resource: g.md}
license: licenses/MIT.txt
`
	got := PathFields(frontmatter.Read("---\n"+all+"---\n").Data(), true)
	want := []string{"resource", "superseded_by", "sources[0].resource", "sources[2].resource", "sources[4].resource",
		"computation", "executor.resource", "attester.resource", "license"}
	if !slices.Equal(labels(got), want) {
		t.Fatalf("labels = %q, want %q", labels(got), want)
	}
	if got[3].KeyPath[0] != "sources" || got[3].KeyPath[1] != "2" || got[3].KeyPath[2] != "resource" || got[3].Value.Value != "d.md" {
		t.Errorf("sources[2].resource = %+v", got[3])
	}

	for _, c := range []struct {
		name, fm string
		root     bool
		want     []string
	}{
		{"computation family needs the type", "type: Note\ncomputation: e.md\nexecutor: {resource: f.md}\n", false, nil},
		{"license needs the root index", "license: licenses/MIT.txt\n", false, nil},
		{"an SPDX expression is no path", "license: MIT OR Apache-2.0\n", true, nil},
		{"a single mapping is a list of one", "sources: {resource: c.md}\n", false, []string{"sources[0].resource"}},
		{"blank and non-string values say nothing", "resource: ''\nsuperseded_by: 5\nsources: [{resource: 7}]\n", false, nil},
		{"executor needs a mapping", "type: Attested Computation\nexecutor: f.md\n", false, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := labels(PathFields(frontmatter.Read("---\n"+c.fm+"---\n").Data(), c.root)); !slices.Equal(got, c.want) {
				t.Errorf("labels = %q, want %q", got, c.want)
			}
		})
	}
}
