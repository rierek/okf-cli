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

// bodyLink is one `/` link of a body that the step `links` judges: Rel is its rewrite (empty when it
// stays), Kind the finding it earns (`ambiguous`, `unresolvable`, `dangling`, or none) with Detail,
// Fallback whether it resolves only through a legacy fallback.
type bodyLink struct {
	linkscan.MdLink
	Rel, Suffix  string
	Kind, Detail string
	Fallback     bool
}

// scanLinks judges every body link of the file ap that is written from the catalogue root (D83). A
// `/` link that does not resolve from the bundle root names the catalogue: it is to become the
// relative link to that location (D80 encoding), also when the target is missing (`dangling`). One
// that resolves from the bundle root stays, and is `ambiguous` when its first segment is a sibling
// bundle. One that resolves nowhere stays (`unresolvable`). URLs, anchors, relative links, wikilinks
// and every dead zone (code, comments, sync spans) are none; a managed `okf:index` block is read by
// the same rule.
func (m *migrateRun) scanLinks(ap, body string) []bodyLink {
	src, ok := m.layout.BundleOf(ap)
	if !ok {
		return nil
	}
	probe := filepath.Join(m.layout.Root(), "_.md") // a catalogue-root file reads `/` as the catalogue root
	var out []bodyLink
	for _, l := range linkscan.MdLinks(body) {
		if !strings.HasPrefix(l.Target, "/") || strings.HasPrefix(l.Target, "//") {
			continue
		}
		path, suffix := splitSuffix(l.Target)
		if strings.Trim(path, "/") == "" {
			continue
		}
		bl := bodyLink{MdLink: l, Suffix: suffix}
		if m.layout.Kind() != okflink.Catalogue { // a single bundle knows no catalogue: a `/` link that misses may name one
			if !m.layout.Resolve(ap, l.Target, okflink.BodyLink).Exists {
				bl.Kind, bl.Detail = "unresolvable", "link "+l.Target+" does not resolve from the bundle root and the catalogue is unknown (--mount <catalogue>/<name> reads it): kept"
				out = append(out, bl)
			}
			continue
		}
		if t := m.layout.Resolve(ap, l.Target, okflink.BodyLink); t.Exists && t.Fallback == okflink.NoFallback {
			first, _, _ := strings.Cut(strings.TrimLeft(path, "/"), "/")
			if first != src.Name && m.isBundle(first) {
				bl.Kind, bl.Detail = "ambiguous", "link "+l.Target+" resolves from the bundle root, and "+first+" is also a bundle: kept"
				out = append(out, bl)
			}
			continue
		} else {
			bl.Fallback = t.Exists
		}
		t := m.layout.Resolve(probe, l.Target, okflink.BodyLink)
		_, inBundle := m.layout.BundleOf(t.Abs)
		switch {
		case t.Kind == okflink.External || (!t.Exists && !inBundle):
			bl.Kind, bl.Detail = "unresolvable", "link "+l.Target+" resolves neither from the bundle root nor through the catalogue: kept"
		default:
			if !t.Exists {
				bl.Kind, bl.Detail = "dangling", "link "+l.Target+" names no file at "+m.layout.CataloguePath(t.Abs)+": rewritten"
			}
			bl.Rel = m.layout.Link(ap, t.Abs, false)
			if strings.HasSuffix(path, "/") && !strings.HasSuffix(bl.Rel, "/") {
				bl.Rel += "/"
			}
		}
		out = append(out, bl)
	}
	return out
}

// linkText is text with the links scanLinks rewrites replaced, their findings reported under `links`.
func (m *migrateRun) linkText(ap, path, text string) string {
	body := frontmatter.Read(text).Body
	head := text[:len(text)-len(body)]
	var b strings.Builder
	last := 0
	for _, l := range m.scanLinks(ap, body) {
		if l.Kind != "" {
			m.finding(path, "links", l.Kind, l.Detail)
		}
		if l.Rel == "" {
			continue
		}
		b.WriteString(body[last:l.Start])
		b.WriteString(l.Rel + l.Suffix)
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
