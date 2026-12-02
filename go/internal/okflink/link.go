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
// stay raw, in NFC. A `?query#fragment` is the caller's to append. Resolve reads the result back to dstAbs.
func (l *Layout) Link(srcAbs, dstAbs string, rooted bool) string {
	src, dst := l.toVirtual(filepath.Clean(srcAbs)), l.toVirtual(filepath.Clean(dstAbs))
	if rooted {
		sb, sok := l.BundleOf(srcAbs)
		db, dok := l.BundleOf(dstAbs)
		if sok && dok && sb.Root == db.Root {
			if rel, err := filepath.Rel(l.toVirtual(sb.Root), dst); err == nil {
				if rel == "." {
					return "/"
				}
				return "/" + encodePath(filepath.ToSlash(rel))
			}
		}
	}
	rel, err := filepath.Rel(filepath.Dir(src), dst)
	if err != nil {
		return encodePath(filepath.ToSlash(dst))
	}
	return encodePath(filepath.ToSlash(rel))
}

// encodePath is p in NFC with every ASCII byte outside the unreserved set and `/` percent-encoded.
func encodePath(p string) string {
	p = norm.NFC.String(p)
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c >= 0x80, c == '/', c == '-', c == '.', c == '_', c == '~',
			c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}
