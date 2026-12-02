package linkscan

import (
	"slices"
	"strings"
)

// MdLink is one link destination of a markdown text. Target is text[Start:End], exactly as
// written: the destination without the angle brackets of `<dest>` and without a title, so a
// writer that replaces [Start, End) rewrites the destination and nothing around it.
type MdLink struct {
	Target     string
	Start, End int
	Image      bool // `![alt](dest)`
	Definition bool // reference definition `[id]: dest "Title"`
	// Open is the index of the `[` that opens the text of an inline link and Close the index after
	// its `)`: [Open, Close) is the whole link. Both are Start for a definition.
	Open, Close int
}

// MdLinks is the link destinations of a Markdown body in file order, read like CommonMark: inline
// links `[text](dest "title")` (also with an empty or bracketed text, `<dest>`, balanced
// parentheses), images and reference definitions. A definition is lenient on purpose: it may follow
// paragraph text, which CommonMark would read as text. Code spans and blocks, comments and sync
// spans are dead zones (DeadZoneMask), so a link there is none. An empty destination and one that
// touches a dead zone are no link. The text is a body: pass what follows the frontmatter, which is
// neither parsed nor masked here (path fields go through okflink). Spans address the given text.
func MdLinks(text string) []MdLink {
	masked := DeadZoneMask(text, false)
	links := append(definitionLinks(text, masked), inlineLinks(text, masked)...)
	slices.SortFunc(links, func(a, b MdLink) int { return a.Start - b.Start })
	return links
}

// opener is an unclosed `[` of the inline scan. A link inside link text deactivates the openers of
// the links around it, as in CommonMark; an image opener stays active.
type opener struct {
	pos             int
	image, inactive bool
}

// inlineLinks scans for `]` followed by `(`, pairs it with its `[` and parses the destination.
func inlineLinks(text, m string) []MdLink {
	var links []MdLink
	var opens []opener
	for i := 0; i < len(m); i++ {
		switch m[i] {
		case '\\':
			i++
		case '[':
			opens = append(opens, opener{pos: i, image: i > 0 && m[i-1] == '!' && !escaped(m, i-1)})
		case ']':
			if len(opens) == 0 {
				continue
			}
			open := opens[len(opens)-1]
			opens = opens[:len(opens)-1]
			if open.inactive || i+1 >= len(m) || m[i+1] != '(' {
				continue
			}
			start, end, closed, ok := inlineDest(m, i+2)
			if !ok {
				continue
			}
			links = append(links, MdLink{Target: text[start:end], Start: start, End: end, Image: open.image, Open: open.pos, Close: closed})
			if !open.image {
				for j := range opens {
					opens[j].inactive = opens[j].inactive || !opens[j].image
				}
			}
		}
	}
	return links
}

// escaped reports whether the byte at i is escaped by an odd run of backslashes in front of it.
func escaped(m string, i int) bool {
	n := 0
	for i-n-1 >= 0 && m[i-n-1] == '\\' {
		n++
	}
	return n%2 == 1
}

// inlineDest parses `dest "title" )` after an opening parenthesis at i-1 and returns the
// destination span.
func inlineDest(m string, i int) (start, end, closed int, ok bool) {
	start, end, next, ok := parseDest(m, skipSpace(m, i, true))
	if !ok {
		return 0, 0, 0, false
	}
	j := skipSpace(m, next, true)
	if j < len(m) && m[j] == ')' {
		return start, end, j + 1, true
	}
	if j == next {
		return 0, 0, 0, false
	}
	t := titleEnd(m, j)
	if t < 0 {
		return 0, 0, 0, false
	}
	k := skipSpace(m, t, true)
	return start, end, k + 1, k < len(m) && m[k] == ')'
}

// definitionLinks finds `[label]: dest "title"` at the start of a line, up to three spaces in.
func definitionLinks(text, m string) []MdLink {
	var links []MdLink
	for ls := 0; ls < len(m); {
		le := lineEnd(m, ls)
		if start, end, ok := definitionDest(m, ls, le); ok {
			links = append(links, MdLink{Target: text[start:end], Start: start, End: end, Definition: true, Open: start, Close: start})
		}
		ls = le + 1
	}
	return links
}

// definitionDest parses the definition on the line [ls, le) and returns the destination span.
func definitionDest(m string, ls, le int) (start, end int, ok bool) {
	i := ls
	for i < le && i < ls+3 && m[i] == ' ' {
		i++
	}
	if i >= le || m[i] != '[' || i+1 >= le || m[i+1] == '^' {
		return 0, 0, false
	}
	labeled := false
	for i++; i < le && m[i] != ']'; i++ {
		switch m[i] {
		case '[':
			return 0, 0, false
		case '\\':
			i++
		case ' ', '\t':
		default:
			labeled = true
		}
	}
	if !labeled || i+1 >= le || m[i+1] != ':' {
		return 0, 0, false
	}
	start, end, next, ok := parseDest(m, skipSpace(m, i+2, true))
	if !ok {
		return 0, 0, false
	}
	le = lineEnd(m, next)
	rest := skipSpace(m, next, false)
	if rest >= le {
		return start, end, true
	}
	if rest > next {
		if t := titleEnd(m, rest); t >= 0 && skipSpace(m, t, false) >= le {
			return start, end, true
		}
	}
	return 0, 0, false
}

// parseDest reads a destination at i: `<...>` (no line end, no bare `<`) or a run without
// whitespace or control characters whose parentheses balance. next is the position after it. A
// destination that is empty or holds a masked byte fails.
func parseDest(m string, i int) (start, end, next int, ok bool) {
	if i >= len(m) {
		return 0, 0, 0, false
	}
	if m[i] == '<' {
		for j := i + 1; j < len(m); j++ {
			switch m[j] {
			case '\\':
				j++
			case '\n', '<':
				return 0, 0, 0, false
			case '>':
				return checkDest(m, i+1, j, j+1)
			}
		}
		return 0, 0, 0, false
	}
	depth := 0
	j := i
scan:
	for ; j < len(m); j++ {
		switch c := m[j]; {
		case c == '\\' && j+1 < len(m) && isASCIIPunct(m[j+1]):
			j++
		case c <= ' ' && c != 0 || c == 0x7f:
			break scan
		case c == '(':
			depth++
		case c == ')':
			if depth == 0 {
				break scan
			}
			depth--
		}
	}
	if depth != 0 {
		return 0, 0, 0, false
	}
	return checkDest(m, i, j, j)
}

func checkDest(m string, start, end, next int) (int, int, int, bool) {
	if start == end || strings.IndexByte(m[start:end], 0) >= 0 {
		return 0, 0, 0, false
	}
	return start, end, next, true
}

// titleEnd is the position after the title that opens at i (`"..."`, `'...'` or `(...)`), or -1.
func titleEnd(m string, i int) int {
	if i >= len(m) {
		return -1
	}
	closer := m[i]
	switch closer {
	case '(':
		closer = ')'
	case '"', '\'':
	default:
		return -1
	}
	for j := i + 1; j < len(m); j++ {
		switch m[j] {
		case '\\':
			j++
		case closer:
			return j + 1
		case '(':
			if closer == ')' {
				return -1
			}
		}
	}
	return -1
}

// skipSpace is the first position at or after i that is no blank; with nl one line end is
// skipped too.
func skipSpace(m string, i int, nl bool) int {
	for i < len(m) {
		switch m[i] {
		case ' ', '\t', '\r':
		case '\n':
			if !nl {
				return i
			}
			nl = false
		default:
			return i
		}
		i++
	}
	return i
}

// lineEnd is the position of the line end at or after i, or len(m).
func lineEnd(m string, i int) int {
	if nl := strings.IndexByte(m[i:], '\n'); nl >= 0 {
		return i + nl
	}
	return len(m)
}

func isASCIIPunct(c byte) bool {
	return c > ' ' && c < 0x7f && !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z')
}
