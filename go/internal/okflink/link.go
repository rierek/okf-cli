package okflink

import (
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Link is the spec 0.3 link text that leads from the file srcAbs to dstAbs: relative to the source's
// directory (no leading `./`), or, when rooted is set and both lie in the same bundle, `/` followed by
// the path from the bundle root (a path field, D68). A target in another bundle or in the catalogue
// root is always relative (D67), whatever rooted says. Every ASCII byte of a path segment that is no
// letter, digit, `-`, `.`, `_` or `~` is percent-encoded with upper-case hex; non-ASCII characters
// stay raw, in NFC, except U+00A0, U+0085, U+2028 and U+2029, which Markdown reads as whitespace or line
// breaks. A `?query#fragment` is the caller's to append. Resolve reads the result back to dstAbs.
// Both paths must be absolute: a relative one has no place in the layout.
func (l *Layout) Link(srcAbs, dstAbs string, rooted bool) string {
	src, dst := l.toVirtual(filepath.Clean(srcAbs)), l.toVirtual(filepath.Clean(dstAbs))
	if rooted {
		sb, sok := l.BundleOf(srcAbs)
		db, dok := l.BundleOf(dstAbs)
		if sok && dok && sb.Root == db.Root {
			rel, _ := filepath.Rel(l.toVirtual(sb.Root), dst)
			if rel == "." {
				return "/"
			}
			return "/" + EncodePath(filepath.ToSlash(rel))
		}
	}
	rel, _ := filepath.Rel(filepath.Dir(src), dst)
	return EncodePath(filepath.ToSlash(rel))
}

// EncodePath is the D80 encoding of a slash-separated path: p in NFC with every ASCII byte outside the unreserved set and `/`, and the four
// Unicode whitespace and line-break characters, percent-encoded.
func EncodePath(p string) string {
	p = norm.NFC.String(p)
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for _, r := range p {
		switch {
		case r == 0xA0, r == 0x85, r == 0x2028, r == 0x2029:
			for _, c := range []byte(string(r)) {
				b.WriteByte('%')
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&15])
			}
		case r >= 0x80, r == '/', r == '-', r == '.', r == '_', r == '~',
			r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[r>>4])
			b.WriteByte(hex[r&15])
		}
	}
	return b.String()
}
