package okflink

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
)

// Form says where a value stands: a link in a body or a path field of the frontmatter. Only a path
// field gets the bundle-root fallback (§6.2).
type Form int

const (
	BodyLink Form = iota
	PathField
)

// Kind classifies a resolved value.
type Kind int

const (
	// Empty is an empty or fragment-only value: it names the source file itself.
	Empty Kind = iota
	// URL has a URI scheme or starts with `//`; nothing is read.
	URL
	// InBundle lies inside the bundle of its source.
	InBundle
	// InCatalogue lies in another bundle of the catalogue, or is a file directly in the catalogue
	// root; only a source in a non-external bundle of a catalogue layout gets it.
	InCatalogue
	// External lies outside every place the layout knows; it is never read.
	External
)

// FallbackKind names the reading that made a value resolve after the §6 reading missed.
type FallbackKind int

const (
	NoFallback FallbackKind = iota
	// BundleRoot is the §6.2 fallback (validate.py W119): a bare path field of a legacy bundle
	// that exists from the bundle root.
	BundleRoot
	// LegacyCatalogue is the okf-cli legacy reading: a `/` value of a legacy bundle that misses
	// from the bundle root but names a bundle or file of the catalogue root.
	LegacyCatalogue
)

// Target is the result of Resolve. Abs is the absolute path with the on-disk spelling when the
// target exists (empty for Empty and URL). Suffix is the `?query` and `#fragment` as written.
// Exists and Readable are false for External, which is never touched. Readable is the §3.2
// membership of an existing target: no dot segment below its bundle root, real path inside the real
// root; a catalogue-root file is Readable when it is a regular file. Bundle is the bundle that holds
// the target (zero for a catalogue-root file and for External).
type Target struct {
	Kind             Kind
	Abs, Suffix      string
	Exists, Readable bool
	Fallback         FallbackKind
	Bundle           Bundle
}

var schemeRE = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// Resolve is the one §6 reading of a link or path field value written in the file srcAbs:
// any URI scheme or a leading `//` is a URL; the suffix from the first `?` or `#` is cut off
// verbatim and the rest percent-decoded; a leading `/` means the root of the source's bundle, else
// the source file's directory. A miss on disk is retried with the NFC form of each segment. A
// legacy bundle (0.2 or earlier, undeclared) also gets the two fallbacks of Target.Fallback; a
// bundle that declares 0.3 or later gets none.
func (l *Layout) Resolve(srcAbs, raw string, form Form) Target {
	if schemeRE.MatchString(raw) || strings.HasPrefix(raw, "//") {
		return Target{Kind: URL}
	}
	path, suffix := raw, ""
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		path, suffix = raw[:i], raw[i:]
	}
	path = UnescapePath(path)
	if path == "" {
		return Target{Kind: Empty, Suffix: suffix}
	}
	rooted := strings.HasPrefix(path, "/")
	rest := strings.TrimLeft(path, "/")
	src, ok := l.BundleOf(srcAbs)
	if !ok {
		return l.resolveFromOutside(srcAbs, rooted, rest, suffix)
	}
	base := filepath.Dir(srcAbs)
	if rooted {
		base = src.Root
	}
	t := l.classify(src, l.fromVirtual(filepath.Join(l.toVirtual(base), rest)))
	t.Suffix = suffix
	if t.Kind != InBundle || t.Exists || !src.Legacy {
		return t
	}
	// The target misses and the source bundle is legacy: try the two fallbacks.
	if form == PathField && !rooted {
		alt := l.classify(src, filepath.Join(src.Root, rest))
		if alt.Kind == InBundle && alt.Exists {
			alt.Suffix, alt.Fallback = suffix, BundleRoot
			return alt
		}
	}
	if rooted && l.kind == Catalogue && !src.External {
		if alt, ok := l.inCatalogue(l.fromVirtual(filepath.Join(l.toVirtual(l.root), rest))); ok && alt.Exists {
			alt.Suffix, alt.Fallback = suffix, LegacyCatalogue
			if within(src.Root, alt.Abs) {
				alt.Kind = InBundle // the catalogue reading names the source's own bundle
			}
			return alt
		}
	}
	return t
}

// resolveFromOutside reads a value written in a file that lies in no bundle. A file directly in the
// catalogue root reads from the root (`/` too) and finds the bundles and root files of the
// catalogue; any other such file finds nothing it may read.
func (l *Layout) resolveFromOutside(srcAbs string, rooted bool, rest, suffix string) Target {
	base := filepath.Dir(srcAbs)
	if rooted {
		base = l.root
	}
	p := l.fromVirtual(filepath.Join(l.toVirtual(base), rest))
	if l.kind == Catalogue && filepath.Dir(srcAbs) == l.root {
		if t, ok := l.inCatalogue(p); ok {
			t.Suffix = suffix
			return t
		}
	}
	return Target{Kind: External, Abs: p, Suffix: suffix}
}

// classify is the kind and the on-disk state of the lexical absolute path p for a source in src.
func (l *Layout) classify(src Bundle, p string) Target {
	if within(src.Root, p) {
		return l.onDisk(InBundle, src, p)
	}
	if l.kind != Catalogue || src.External {
		return Target{Kind: External, Abs: p}
	}
	if t, ok := l.inCatalogue(p); ok {
		return t
	}
	return Target{Kind: External, Abs: p}
}

// inCatalogue is the target for a path inside a bundle of the layout or directly in the catalogue
// root; ok is false for any other path. Anything directly in the catalogue root is InCatalogue
// whatever it is (a file, a directory, a link); callers decide by Exists and Readable.
func (l *Layout) inCatalogue(p string) (Target, bool) {
	if b, ok := l.BundleOf(p); ok {
		return l.onDisk(InCatalogue, b, p), true
	}
	if filepath.Dir(p) == l.root {
		return l.onDisk(InCatalogue, Bundle{Root: l.root}, p), true
	}
	return Target{}, false
}

// onDisk fills Abs, Exists, Readable and Bundle of a target below holder.Root. A holder without
// name is the catalogue root itself.
func (l *Layout) onDisk(kind Kind, holder Bundle, p string) Target {
	t := Target{Kind: kind, Abs: p}
	rel, _ := filepath.Rel(holder.Root, p)
	abs, exists := matchOnDisk(holder.Root, rel)
	if !exists {
		return t
	}
	t.Abs, t.Exists = abs, true
	if holder.Name == "" {
		info, err := os.Lstat(abs) // a symbolic link in the catalogue root is no readable file
		t.Readable = err == nil && info.Mode().IsRegular()
		return t
	}
	t.Bundle = holder
	t.Readable = catalogue.InBundle(holder.Root, abs)
	return t
}

// matchOnDisk looks rel up below the existing directory root. A path that exists byte for byte is
// returned as is; else each segment is matched against its directory's entries by NFC equality and
// the on-disk spelling is returned. A miss returns the lexical path.
func matchOnDisk(root, rel string) (string, bool) {
	p := filepath.Join(root, rel)
	if _, err := os.Stat(p); err == nil {
		return p, true
	}
	cur := root
	for _, seg := range strings.Split(rel, string(filepath.Separator)) {
		if seg == "." {
			continue
		}
		if _, err := os.Stat(filepath.Join(cur, seg)); err == nil {
			cur = filepath.Join(cur, seg)
			continue
		}
		entries, err := os.ReadDir(cur)
		if err != nil {
			return p, false
		}
		want, found := norm.NFC.String(seg), false
		for _, e := range entries {
			if norm.NFC.String(e.Name()) == want {
				cur, found = filepath.Join(cur, e.Name()), true
				break
			}
		}
		if !found {
			return p, false
		}
	}
	return cur, true
}

// within reports whether p lies inside dir (or is dir), lexically.
func within(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// CataloguePath is abs as a slash-separated path below the catalogue root; in a mount view the mounted
// directory counts as `<catalogue>/<name>`.
func (l *Layout) CataloguePath(abs string) string {
	rel, _ := filepath.Rel(l.root, l.toVirtual(abs))
	return filepath.ToSlash(rel)
}

// toVirtual and fromVirtual map between a mounted bundle's directory and the place `<catalogue>/<name>`
// it resolves from; both are identity for a layout without mount.
func (l *Layout) toVirtual(p string) string   { return swapPrefix(p, l.mountDir, l.mountVirtual) }
func (l *Layout) fromVirtual(p string) string { return swapPrefix(p, l.mountVirtual, l.mountDir) }

func swapPrefix(p, from, to string) string {
	if from == "" || !within(from, p) {
		return p
	}
	rel, _ := filepath.Rel(from, p)
	return filepath.Join(to, rel)
}

// UnescapePath is the percent-decoding of a path: a valid %XX becomes its byte, an invalid escape stays
// literal, `+` stays a plus.
func UnescapePath(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b.WriteByte(unhex(s[i+1])<<4 | unhex(s[i+2]))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}
