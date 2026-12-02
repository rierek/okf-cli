package check

import (
	"fmt"

	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// The path-field rules (§6.2, §8.1): the paths a concept names in its frontmatter resolve to a file in
// its bundle. A URL, `//` and a path that leaves the bundle are no business of the check.

// pathFieldsOf are the path fields the file is checked for: all of a concept, the `license` of the
// bundle-root index.md.
func pathFieldsOf(c *fileCtx) []spec.PathField {
	switch {
	case c.isConcept:
		return spec.PathFields(c.fm, false)
	case c.isBundleRootIndex() && c.hasFM:
		var license []spec.PathField
		for _, f := range spec.PathFields(c.fm, true) {
			if f.Label == "license" {
				license = append(license, f)
			}
		}
		return license
	}
	return nil
}

// resolvedPathFields pairs each path field of the file with its resolution.
func resolvedPathFields(c *fileCtx) (fields []spec.PathField, targets []okflink.Target) {
	for _, f := range pathFieldsOf(c) {
		fields = append(fields, f)
		targets = append(targets, c.run.layout.Resolve(c.ap, f.Value.Value, okflink.PathField))
	}
	return fields, targets
}

// checkPathField (§6.2): a path field names a file of the bundle. A path of a v0.3 bundle that holds
// only from the bundle root, or a host path such as `~/x` or `/Users/x/y`, does not resolve.
func checkPathField(c *fileCtx) []string {
	var out []string
	fields, targets := resolvedPathFields(c)
	for i, f := range fields {
		if t := targets[i]; (t.Kind == okflink.InBundle || t.Kind == okflink.InCatalogue) && !t.Exists {
			if f.Label == "license" {
				out = append(out, fmt.Sprintf("`license` %s is not an SPDX expression or a file in the bundle", pytext.ReprStr(f.Value.Value)))
				continue
			}
			out = append(out, fmt.Sprintf("`%s` %s does not resolve to a file in the bundle", f.Label, pytext.ReprStr(f.Value.Value)))
		}
	}
	return out
}

// checkPathFieldFallback (§6.2): in a bundle that declares 0.2 or nothing, a bare path field that holds
// only from the bundle root still reads; the 0.3 form is `/`-rooted.
func checkPathFieldFallback(c *fileCtx) []string {
	var out []string
	fields, targets := resolvedPathFields(c)
	for i, f := range fields {
		if t := targets[i]; t.Fallback == okflink.BundleRoot && t.Exists {
			out = append(out, fmt.Sprintf("`%s` %s resolves only from the bundle root, through the v0.2 fallback; write it as /%s",
				f.Label, pytext.ReprStr(f.Value.Value), f.Value.Value))
		}
	}
	return out
}
