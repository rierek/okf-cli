package adopt

import (
	"path/filepath"
	"sort"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/linkscan"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
)

// linkEdit is one rewritten link destination.
type linkEdit struct {
	file     string // repo path of the file as it is now
	from, to string
}

// rewriteLinks is the text of file with every link rewritten that must change because the file or
// its target moves. moves maps absolute old paths to absolute new paths. A link is read where the
// file is now and written for where it will be: relative from the directory of the new place
// (D67), in the D80 encoding, whatever form it had; `?query#fragment` stays. A link to a file that
// moves is rewritten in every file; a link of a moved file to a file that stays is rewritten
// because its base changes. Links with a scheme, without a path or that miss on disk stay as they
// are.
func rewriteLinks(layout *okflink.Layout, text, file string, moves map[string]string) (string, []linkEdit) {
	if !strings.Contains(text, "](") && !strings.Contains(text, "]:") {
		return text, nil
	}
	at := file
	if to, ok := moves[file]; ok {
		at = to
	}
	type span struct {
		start, end int
		to         string
	}
	var spans []span
	var edits []linkEdit
	for _, m := range linkscan.MdLinks(text) {
		abs, suffix, ok := linkTarget(layout, file, m.Target)
		if !ok {
			continue
		}
		dest, moved := moves[abs]
		if !moved {
			if at == file || !exists(abs) {
				continue
			}
			dest = abs
		}
		to := layout.Link(at, dest, false) + suffix
		if to == m.Target {
			continue
		}
		spans = append(spans, span{m.Start, m.End, to})
		edits = append(edits, linkEdit{file: file, from: m.Target, to: to})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start > spans[j].start })
	for _, s := range spans {
		text = text[:s.start] + s.to + text[s.end:]
	}
	return text, edits
}

// linkTarget is the absolute path a link written in file names and its `?query#fragment`. A
// rooted link (`/…`) is read by the layout, as the bundle root of the file; anything else is a path
// from the directory of the file, inside the catalogue or not. ok is false for a URL, an empty or
// fragment-only value and a rooted link that names nothing of the layout.
func linkTarget(layout *okflink.Layout, file, raw string) (abs, suffix string, ok bool) {
	t := layout.Resolve(file, raw, okflink.BodyLink)
	switch t.Kind {
	case okflink.Empty, okflink.URL:
		return "", "", false
	case okflink.InBundle, okflink.InCatalogue:
		return t.Abs, t.Suffix, t.Abs != ""
	}
	path := raw
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		path, suffix = raw[:i], raw[i:]
	}
	if strings.HasPrefix(path, "/") {
		return "", "", false
	}
	return filepath.Join(filepath.Dir(file), okflink.UnescapePath(path)), suffix, true
}
