package check

import (
	"fmt"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/linkscan"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
)

// The body-link rules (§6.1): a link of a concept names a file of its bundle. They read the links of
// the body with linkscan.MdLinks (images, code and `#`-only anchors are no link here) and resolve
// them with the one §6 reading; a URL, a path outside the bundle and a link into an external bundle
// are no business of the okf/ rules.

// resolvedLink is one body link of a concept with its resolution.
type resolvedLink struct {
	raw    string
	target okflink.Target
}

// bodyLinks are the resolved, non-image links of the body of a concept.
func bodyLinks(c *fileCtx) []resolvedLink {
	var out []resolvedLink
	for _, l := range linkscan.MdLinks(c.body) {
		if l.Image || strings.HasPrefix(l.Target, "#") {
			continue
		}
		out = append(out, resolvedLink{l.Target, c.run.layout.Resolve(c.ap, l.Target, okflink.BodyLink)})
	}
	return out
}

// checkLinkResolves (§6.1): a link to a place in the bundle names a file that exists.
func checkLinkResolves(c *fileCtx) []string {
	var out []string
	for _, l := range bodyLinks(c) {
		if l.target.Kind == okflink.InBundle && !l.target.Exists {
			out = append(out, fmt.Sprintf("link target %s is not in the bundle", pytext.ReprStr(l.raw)))
		}
	}
	return out
}

// catalogueRefs are the links and path fields of a concept as written and resolved.
func catalogueRefs(c *fileCtx) (labels []string, targets []okflink.Target) {
	fields, ts := resolvedPathFields(c)
	for i, f := range fields {
		labels = append(labels, "`"+f.Label+"` "+pytext.ReprStr(f.Value.Value))
		targets = append(targets, ts[i])
	}
	for _, l := range bodyLinks(c) {
		labels = append(labels, "link "+pytext.ReprStr(l.raw))
		targets = append(targets, l.target)
	}
	return labels, targets
}

// checkCatalogueLinkResolves: a link or path field that reaches into another bundle of the catalogue
// names a file that exists. Only a concept of an own bundle reaches there.
func checkCatalogueLinkResolves(c *fileCtx) []string {
	var out []string
	labels, targets := catalogueRefs(c)
	for i, t := range targets {
		if t.Kind == okflink.InCatalogue && !t.Exists {
			out = append(out, labels[i]+" does not exist in the catalogue")
		}
	}
	return out
}

// checkLegacyLink: a `/<bundle>/…` link or path field of a bundle that declares 0.2 or nothing holds
// only from the catalogue root; since 0.3 a `/` link is rooted at the bundle.
func checkLegacyLink(c *fileCtx) []string {
	var out []string
	labels, targets := catalogueRefs(c)
	for i, t := range targets {
		if t.Fallback == okflink.LegacyCatalogue && t.Exists {
			out = append(out, labels[i]+" holds only from the catalogue root; `okf migrate` rewrites it for 0.3")
		}
	}
	return out
}
