package linkscan

import (
	"iter"
	"os"
	"path/filepath"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
)

// Link is one markdown link of a file: its target text as written (without angle brackets and
// title), the absolute path it resolves to and the locator's verdict. Kind is InBundle, InCatalogue
// or External; Exists is false for External, which is never looked up.
type Link struct {
	Raw, Resolved string
	Kind          okflink.Kind
	Exists        bool
	Fallback      okflink.FallbackKind
}

// SourceLink is a Link together with the file that holds it. Source is that file's path relative
// to the scan root, slash separated.
type SourceLink struct {
	Source string
	Link
}

// Ref is one row of a reference matrix: the source file (relative to the scan root, slash
// separated) and the link target text as written there.
type Ref struct{ Source, Raw string }

// Outbound is one outbound link of a file: the target text as written, the absolute path it
// resolves to, whether that path exists and whether it lies outside what the layout knows.
type Outbound struct {
	Raw, Target      string
	Exists, External bool
}

// FileMdLinks is the markdown links of the body of one file, in file order, resolved through the
// layout (§6). The links are those of MdLinks, reference definitions included (one link per
// `[id]: dest`; a usage `[text][id]` is no second one), so a link in code, a comment or a sync span is
// none, and neither is one in the frontmatter. A value with a URI scheme or without a path names no
// file and is left out.
func FileMdLinks(layout *okflink.Layout, ap string) ([]Link, error) {
	text, err := catalogue.ReadFile(ap)
	if err != nil {
		return nil, err
	}
	links := []Link{}
	for _, m := range MdLinks(frontmatter.Read(text).Body) {
		t := layout.Resolve(ap, m.Target, okflink.BodyLink)
		if t.Kind == okflink.URL || t.Kind == okflink.Empty {
			continue
		}
		links = append(links, Link{m.Target, t.Abs, t.Kind, t.Exists, t.Fallback})
	}
	return links, nil
}

// IterMdLinks yields every markdown link of every file of IterRenameScanMd(scanRoot), file by file.
// It has the same traversal and the same dead-zone mask as the wikilink half of a rename, so the
// two halves of one move cannot disagree about which files and which occurrences they cover. A
// root-level walk alone cannot enter a symlinked bundle, which left a mounted file with its
// wikilink rewritten and its markdown link dangling in the same line.
//
// A failure (the root cannot be listed, a file cannot be read) is yielded once as the error of
// the last pair; the sequence ends after it.
func IterMdLinks(layout *okflink.Layout) iter.Seq2[SourceLink, error] {
	scanRoot := layout.Root()
	return func(yield func(SourceLink, error) bool) {
		files, err := IterRenameScanMd(scanRoot)
		if err != nil {
			yield(SourceLink{}, err)
			return
		}
		for ap := range files {
			rel, err := relpath(ap, scanRoot)
			if err != nil {
				yield(SourceLink{}, err)
				return
			}
			links, err := FileMdLinks(layout, ap)
			if err != nil {
				yield(SourceLink{}, err)
				return
			}
			for _, l := range links {
				if !yield(SourceLink{filepath.ToSlash(rel), l}, nil) {
					return
				}
			}
		}
	}
}

// OutboundLinks is the markdown links of srcAbs in file order with the existence of each target. An
// external target is not looked up.
func OutboundLinks(layout *okflink.Layout, srcAbs string) ([]Outbound, error) {
	src, err := catalogue.Abspath(srcAbs)
	if err != nil {
		return nil, err
	}
	links, err := FileMdLinks(layout, src)
	if err != nil {
		return nil, err
	}
	out := make([]Outbound, 0, len(links))
	for _, l := range links {
		out = append(out, Outbound{l.Raw, l.Resolved, l.Exists, l.Kind == okflink.External})
	}
	return out, nil
}

// BuildRefMatrix is every markdown link under scanRoot that resolves to targetAbspath, as
// (source file relative to the scan root, link target as written) in scan order. Code, comments
// and sync spans are masked, http(s) and mailto links and anchors are ignored, and both relative
// and catalogue-root-absolute (leading /) links resolve path-wise.
//
// A link that spells its target in another case than the disk does counts when it names the same
// existing file: on a case-insensitive filesystem such a link is live and a rename must rewrite
// it too. That test only runs on a case-equal near miss, so it stays correct on a case-sensitive
// filesystem; when the target itself does not exist the near miss fails with the stat error, as
// Python's os.path.samefile does.
func BuildRefMatrix(layout *okflink.Layout, targetAbspath string) ([]Ref, error) {
	target, err := catalogue.Abspath(targetAbspath)
	if err != nil {
		return nil, err
	}
	lowerTarget := pytext.Lower(target)
	hits := []Ref{}
	for l, err := range IterMdLinks(layout) {
		if err != nil {
			return nil, err
		}
		if l.Kind == okflink.External {
			continue // out of the catalogue or of an external bundle: never an inbound link
		}
		if l.Resolved != target {
			same, err := sameFileNearMiss(l.Resolved, target, lowerTarget)
			if err != nil {
				return nil, err
			}
			if !same {
				continue
			}
		}
		hits = append(hits, Ref{l.Source, l.Raw})
	}
	return hits, nil
}

// sameFileNearMiss reports whether resolved differs from target in case only and both name the
// same file. lowerTarget is pytext.Lower(target).
func sameFileNearMiss(resolved, target, lowerTarget string) (bool, error) {
	if pytext.Lower(resolved) != lowerTarget {
		return false, nil
	}
	ri, err := os.Stat(resolved)
	if err != nil {
		return false, nil // os.path.exists is false
	}
	ti, err := os.Stat(target)
	if err != nil {
		return false, err
	}
	return os.SameFile(ri, ti), nil
}

// RefsDisplay is p as the reference views print it: the scan-root-relative slash path when p is
// under scanRoot, else `~/…` under the home directory, else p unchanged.
func RefsDisplay(scanRoot, p string) (string, error) {
	for _, b := range [...]struct{ base, prefix string }{{scanRoot, ""}, {catalogue.ExpandUser("~"), "~/"}} {
		rel, err := relpath(p, b.base)
		if err != nil {
			return "", err
		}
		if rel != ".." && !strings.HasPrefix(rel, "../") {
			return b.prefix + filepath.ToSlash(rel), nil
		}
	}
	return p, nil
}

// relpath is Python os.path.relpath: the lexical relative path from start to path, both made
// absolute first.
func relpath(path, start string) (string, error) {
	p, err := catalogue.Abspath(path)
	if err != nil {
		return "", err
	}
	s, err := catalogue.Abspath(start)
	if err != nil {
		return "", err
	}
	return filepath.Rel(s, p)
}
