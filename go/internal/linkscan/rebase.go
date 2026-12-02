package linkscan

import (
	"path/filepath"
	"sort"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/okflink"
)

// rewriteLinks is text with the destination of every link that resolves from fileAbs replaced by
// what rewrite returns for it. A link with a URI scheme, without a path or outside the layout is left
// as written, and so is everything around a destination (text, brackets, title).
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
		if t.Kind != okflink.InBundle && t.Kind != okflink.InCatalogue {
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

// Rebase is a Markdown text written in the file fromAbs, written again for the file toAbs: each link
// that resolves from fromAbs is rewritten so that it resolves to the same file from toAbs. A link
// that was rooted (`/…`) stays rooted when the target lies in the bundle of toAbs, else it becomes
// relative; a relative link stays relative (Link, D80 encoding). The `?query#fragment`, URLs and
// everything else stay as written.
func Rebase(l *okflink.Layout, text, fromAbs, toAbs string) string {
	return rewriteLinks(l, text, fromAbs, func(raw string, t okflink.Target) string {
		return l.Link(toAbs, t.Abs, strings.HasPrefix(raw, "/")) + t.Suffix
	})
}

// Normalize is a Markdown text read in the file fileAbs with each resolving link replaced by its
// catalogue-absolute target (`/<bundle>/x.md`, D80 encoding, suffix kept): the form that reads the
// same from every file, so two copies that differ only in link form normalize to one text. A link
// already written catalogue-absolute in canonical spelling is unchanged, also in a bundle that reads
// `/` from its own root: a rooted value that misses there but names a file of the catalogue is read
// as catalogue-absolute, so a block copied before that rule keeps its hash.
func Normalize(l *okflink.Layout, text, fileAbs string) string {
	probe := filepath.Join(l.Root(), "_.md") // a file in the catalogue root reads `/` as catalogue-absolute
	return rewriteLinks(l, text, fileAbs, func(raw string, t okflink.Target) string {
		if strings.HasPrefix(raw, "/") && t.Kind == okflink.InBundle && !t.Exists {
			// a copy written before bundle-rooted links: its `/<bundle>/x.md` still names that file
			if alt := l.Resolve(probe, raw, okflink.BodyLink); alt.Kind == okflink.InCatalogue && alt.Exists {
				t = alt
			}
		}
		return "/" + okflink.EncodePath(l.CataloguePath(t.Abs)) + t.Suffix
	})
}
