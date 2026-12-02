package tagwrite

import (
	"path/filepath"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/linkscan"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/yamlpatch"
)

// linksStep is the registration of the step `links`. Its work is linkText, run on the text the other
// steps produced (also on a file without frontmatter, and on one whose frontmatter `reserved`
// drops), so it plans no frontmatter edit.
func (m *migrateRun) linksStep(*migrateFile) ([]yamlpatch.Edit, error) { return nil, nil }

// linksSelected is whether this run executes the step `links`.
func (m *migrateRun) linksSelected() bool {
	return slices.ContainsFunc(m.steps, func(s migrateStep) bool { return s.name == "links" })
}

// linkText is text with its catalogue-absolute body links rewritten (D83). A `/` link that does not
// resolve from the bundle root names the catalogue: it becomes the relative link to that location
// (D80 encoding, query, fragment, title and angle brackets kept), also when the target is missing
// (finding `dangling`). One that resolves from the bundle root stays, and is an `ambiguous` finding
// when its first segment is a sibling bundle. One that resolves nowhere stays (`unresolvable`).
// URLs, anchors, relative links, wikilinks and every dead zone (code, comments, sync spans) are
// untouched; a managed `okf:index` block is rewritten by the same rule.
func (m *migrateRun) linkText(ap, path, text string) string {
	if m.layout.Kind() != okflink.Catalogue {
		return text
	}
	src, ok := m.layout.BundleOf(ap)
	if !ok {
		return text
	}
	body := frontmatter.Read(text).Body
	head := text[:len(text)-len(body)]
	probe := filepath.Join(m.layout.Root(), "_.md") // a catalogue-root file reads `/` as the catalogue root
	var b strings.Builder
	last := 0
	for _, l := range linkscan.MdLinks(body) {
		if !strings.HasPrefix(l.Target, "/") || strings.HasPrefix(l.Target, "//") {
			continue
		}
		path0, suffix := splitSuffix(l.Target)
		if strings.Trim(path0, "/") == "" {
			continue
		}
		if t := m.layout.Resolve(ap, l.Target, okflink.BodyLink); t.Exists && t.Fallback == okflink.NoFallback {
			first, _, _ := strings.Cut(strings.TrimLeft(path0, "/"), "/")
			if first != src.Name && m.isBundle(first) {
				m.finding(path, "links", "ambiguous", "link "+l.Target+" resolves from the bundle root, and "+first+" is also a bundle: kept")
			}
			continue
		}
		t := m.layout.Resolve(probe, l.Target, okflink.BodyLink)
		_, inBundle := m.layout.BundleOf(t.Abs)
		switch {
		case t.Kind == okflink.External || (!t.Exists && !inBundle):
			m.finding(path, "links", "unresolvable", "link "+l.Target+" resolves neither from the bundle root nor through the catalogue: kept")
			continue
		case !t.Exists:
			m.finding(path, "links", "dangling", "link "+l.Target+" names no file at "+m.layout.CataloguePath(t.Abs)+": rewritten")
		}
		rel := m.layout.Link(ap, t.Abs, false)
		if strings.HasSuffix(path0, "/") && !strings.HasSuffix(rel, "/") {
			rel += "/"
		}
		b.WriteString(body[last:l.Start])
		b.WriteString(rel + suffix)
		last = l.End
	}
	if last == 0 {
		return text
	}
	b.WriteString(body[last:])
	m.changed["links"]++
	return head + b.String()
}

// isBundle is whether name is a bundle of the catalogue (the `_archive` mirror excluded).
func (m *migrateRun) isBundle(name string) bool {
	return slices.ContainsFunc(m.layout.Bundles(), func(b okflink.Bundle) bool { return b.Name == name })
}

// splitSuffix cuts a link target at its first `?` or `#`.
func splitSuffix(target string) (path, suffix string) {
	if i := strings.IndexAny(target, "?#"); i >= 0 {
		return target[:i], target[i:]
	}
	return target, ""
}
