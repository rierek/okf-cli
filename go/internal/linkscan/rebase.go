package linkscan

import (
	"path/filepath"
	"sort"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/okflink"
)

// rewriteLinks is text with the destination of every link that resolves from fileAbs replaced by
// what rewrite returns for it. A link with a URI scheme or without a path is left as written, and so
// is everything around a destination (text, brackets, title). A link that misses is rewritten like
// one that hits, by its lexical target. A rooted miss in a legacy bundle is read from the catalogue root
// (the 0.2 convention), in both readings (rebase and hash). A target outside the bundle and the
// catalogue is rewritten by path arithmetic.
func rewriteLinks(l *okflink.Layout, text, fileAbs string, rewrite func(raw string, t okflink.Target) string) string {
	if !strings.Contains(text, "](") && !strings.Contains(text, "]:") {
		return text
	}
	type edit struct {
		start, end int
		text       string
	}
	var edits []edit
	for _, m := range MdLinks(text) {
		t := l.Resolve(fileAbs, m.Target, okflink.BodyLink)
		if !t.Exists && strings.HasPrefix(m.Target, "/") && isLegacy(l, fileAbs) {
			t = l.Resolve(filepath.Join(l.Root(), "_.md"), m.Target, okflink.BodyLink) // a root file reads `/` from the catalogue root
		}
		if t.Kind == okflink.URL || t.Kind == okflink.Empty {
			continue
		}
		edits = append(edits, edit{m.Start, m.End, rewrite(m.Target, t)})
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	for _, e := range edits {
		text = text[:e.start] + e.text + text[e.end:]
	}
	return text
}

// isLegacy is whether fileAbs lies in a legacy bundle (0.2 or earlier, or undeclared).
func isLegacy(l *okflink.Layout, fileAbs string) bool {
	b, ok := l.BundleOf(fileAbs)
	return ok && b.Legacy
}

// Rebase is a Markdown text written in the file fromAbs, written again for the file toAbs: each link
// that resolves from fromAbs is rewritten so that it resolves to the same file from toAbs. A link
// that was rooted (`/…`) stays rooted when the target lies in the bundle of toAbs, else it becomes
// relative; so does a rooted miss written for a legacy file. A relative link stays relative (Link,
// D80 encoding), also one whose target leaves the bundle or the catalogue. The `?query#fragment`,
// URLs and everything else stay as written.
func Rebase(l *okflink.Layout, text, fromAbs, toAbs string) string {
	return rewriteLinks(l, text, fromAbs, func(raw string, t okflink.Target) string {
		// a rooted miss written for a legacy file is relative: a legacy reader would take `/x` as
		// a path from the catalogue root, relative reads the same everywhere
		rooted := strings.HasPrefix(raw, "/") && t.Kind != okflink.External && (t.Exists || !isLegacy(l, toAbs))
		return l.Link(toAbs, t.Abs, rooted) + t.Suffix
	})
}

// Normalize is a Markdown text read in the file fileAbs with each resolving link replaced by its
// catalogue-relative target (`/<bundle>/x.md`, D80 encoding, suffix kept; a target outside the
// catalogue as `/../x.md`, so no machine path enters a hash): the form that reads the same from
// every file, so two copies that differ only in link form normalize to one text. The reading is
// Resolve's, nothing more: a legacy `/<bundle>/x.md` is read from the catalogue root only where Resolve falls back to it.
func Normalize(l *okflink.Layout, text, fileAbs string) string {
	return rewriteLinks(l, text, fileAbs, func(raw string, t okflink.Target) string {
		return "/" + okflink.EncodePath(l.CataloguePath(t.Abs)) + t.Suffix
	})
}
