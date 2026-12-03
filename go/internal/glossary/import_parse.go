package glossary

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"nas/volume1/data/git/okf-tools/go/internal/pytext"
)

// The three shapes of a Markdown glossary that `import` reads, ported from the parsers of the
// former derivation model (release/0.2.7). They are readers only: nothing here knows the register.
const (
	ShapeBullets = "bullets"
	ShapeTable   = "table"
	ShapeLinked  = "linked"
)

// mdEntry is one entry of a Markdown glossary, before it becomes a term.
type mdEntry struct {
	line        int
	name        string
	short, long string // the first sentence of the definition; the whole definition when longer
	aliases     []string
	avoid       []string
	belongs     string // bullets: the term this one belongs to
	link        string // linked: the target of the trailing link
}

// mdBad is a line inside the zone of a shape that matches none of its patterns.
type mdBad struct {
	line int
	text string
}

// The grammar of the `bullets` shape. Only `- ` lines under the sections Begriffe and
// Abgrenzungen are entries:
//
//   - **Term (ABK)** `key` (gehört zu X) · *status*: Definition. Vermeide: a, b.
//   - **Term** (überholt): Definition.
//   - **Kein Ding:** Definition.
//
// Every part after the bold term is optional except the definition. Trailing references such as
// `(A-568)` stay in the definition text: the core knows no reference type for them.
var (
	zoneBegriffe   = "Begriffe"
	zoneAbgrenzung = "Abgrenzungen"
	reBegriff      = regexp.MustCompile("^- \\*\\*(.+?)\\*\\*(?: `([a-z0-9_]+)`)?(?: \\((.+)\\))? · \\*([^*]+)\\*: (.+)$")
	reUeberholt    = regexp.MustCompile(`^- \*\*(.+?)\*\* \((überholt)\): (.+)$`)
	reKein         = regexp.MustCompile(`^- \*\*([^*]+?):\*\* (.+)$`)
	reHeadAlias    = regexp.MustCompile(`^(.+?) \(([^()]+)\)$`)
	reAvoid        = regexp.MustCompile(` Vermeide: (.+?)\.?$`)
	abbreviations  = map[string]bool{"bzw": true, "ggf": true, "vgl": true, "inkl": true, "evtl": true, "ca": true, "nr": true, "usw": true, "etc": true, "bspw": true, "vs": true}
)

// mdBlank cleans a rune of a source: a control character (TAB included) and the line and
// paragraph separators become a space; a format character (bidi overrides, zero-width characters,
// soft hyphen, BOM) is removed. No terminal sequence and no hidden character reaches a term or the output.
func mdBlank(r rune) rune {
	switch {
	case unicode.IsControl(r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r):
		return ' '
	case unicode.Is(unicode.Cf, r):
		return -1
	}
	return r
}

// parseBullets reads a bullets file. A line inside the zone that matches no pattern, an indented
// one included (one entry is one line), is returned as mdBad: nothing is dropped silently.
func parseBullets(text string) (entries []mdEntry, bad []mdBad) {
	section := ""
	for n, line := range strings.Split(text, "\n") {
		n++
		line = strings.Map(mdBlank, line)
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimSpace(line[3:])
			continue
		}
		if section != zoneBegriffe && section != zoneAbgrenzung {
			continue
		}
		indented := strings.TrimSpace(line) != "" && (line[0] == ' ' || line[0] == '\t')
		if !indented && !strings.HasPrefix(line, "- ") {
			continue
		}
		e, ok := mdEntry{}, false
		if !indented {
			e, ok = parseBullet(line, section)
		}
		if !ok {
			bad = append(bad, mdBad{n, line})
			continue
		}
		e.line = n
		entries = append(entries, e)
	}
	return entries, bad
}

// parseBullet splits one line of a zone section.
func parseBullet(line, section string) (e mdEntry, ok bool) {
	var head, key, paren, body string
	if section == zoneBegriffe {
		m := reBegriff.FindStringSubmatch(line)
		if m == nil {
			return e, false
		}
		head, key, paren, body = m[1], m[2], m[3], m[5]
	} else if m := reUeberholt.FindStringSubmatch(line); m != nil {
		head, body = m[1], m[3]
	} else if m := reKein.FindStringSubmatch(line); m != nil {
		head, body = m[1], m[2]
	} else {
		return e, false
	}
	e.name = head
	var kurz string
	if m := reHeadAlias.FindStringSubmatch(head); m != nil {
		e.name = m[1]
		e.aliases = append(e.aliases, m[2])
	}
	switch {
	case strings.HasPrefix(paren, "gehört zu "):
		e.belongs = strings.TrimPrefix(paren, "gehört zu ")
		if m := reHeadAlias.FindStringSubmatch(e.belongs); m != nil {
			e.belongs = m[1]
		}
	case strings.HasPrefix(paren, "kurz "):
		kurz = strings.TrimPrefix(paren, "kurz ")
	case paren != "":
		return e, false
	}
	for _, alias := range []string{kurz, key} {
		if alias != "" && !slices.Contains(e.aliases, alias) {
			e.aliases = append(e.aliases, alias)
		}
	}
	if m := reAvoid.FindStringSubmatchIndex(body); m != nil {
		for _, a := range strings.Split(body[m[2]:m[3]], ",") {
			e.avoid = append(e.avoid, strings.TrimSpace(a))
		}
		body = body[:m[0]]
	}
	e.setDefinition(strings.TrimSpace(body))
	return e, true
}

// setDefinition splits a definition into the summary (first sentence) and, when there is more, the description.
func (e *mdEntry) setDefinition(definition string) {
	e.short = firstSentence(definition)
	if definition != e.short {
		e.long = definition
	}
}

// firstSentence is the text up to the first `. ! ?` that is followed by a space and an uppercase
// letter or `„`. A dot after a single letter ("z. B.") or after a listed abbreviation ("bzw.") ends
// no sentence.
func firstSentence(s string) string {
	r := []rune(s)
	for i, c := range r {
		if c != '.' && c != '!' && c != '?' {
			continue
		}
		j := i + 1
		if j >= len(r) || !unicode.IsSpace(r[j]) {
			continue
		}
		for j < len(r) && unicode.IsSpace(r[j]) {
			j++
		}
		if j >= len(r) || !(unicode.IsUpper(r[j]) || r[j] == '„') {
			continue
		}
		if c == '.' && endsWithAbbreviation(r[:i]) {
			continue
		}
		return string(r[:i+1])
	}
	return s
}

// endsWithAbbreviation reports whether the letters before a dot are one letter or a listed word.
func endsWithAbbreviation(before []rune) bool {
	start := len(before)
	for start > 0 && unicode.IsLetter(before[start-1]) {
		start--
	}
	word := before[start:]
	return len(word) == 1 || abbreviations[pytext.Casefold(string(word))]
}

// The grammar of the `table` shape. The zone is every table whose header has a term column
// (term|begriff) and a definition column (definition|bedeutung); other tables are no entries:
//
//	| Term | Definition | any other column |
//
// The grammar of the `linked` shape. The zone is every `- ` line after the frontmatter:
//
//   - **Term** — Definition. → [text](/target.md)
//   - [Term](/target.md) — Definition.
//
// The second form takes the link label as the term and the link target as the reference; the
// separator is ` — `, ` - ` or `: `. A trailing `→ [text](/other.md)` link wins over the target of the label.
//
// In both shapes the term is the whole cell or bold text, a parenthesis included: `Widget (blue)`
// and `Widget (red)` are two terms.
var (
	termHeads   = []string{"term", "begriff"}
	defHeads    = []string{"definition", "bedeutung"}
	reSeparator = regexp.MustCompile(`^\|[ :|-]*-[ :|-]*$`)
	reLinked    = regexp.MustCompile(`^- \*\*(.+?)\*\* — (.+)$`)
	reLabelled  = regexp.MustCompile(`^- \[([^\]]+)\]\(([^()\s]+)\)(?: — | - |: )(.+)$`)
	reLink      = regexp.MustCompile(` → \[[^\]]*\]\(([^()\s]+)\)$`)
)

// Table states: before a header, in a table that is no zone, after a zone header, inside the rows.
const (
	tableNone = iota
	tableSkip
	tableHeader
	tableRows
)

// What a line of a table file is: running text or a header, a separator that is none, a row of a
// zone table.
const (
	lineOther = iota
	lineBadSeparator
	lineRow
)

// parseTable reads a table file. A row of a zone table that does not parse is returned as mdBad.
func parseTable(text string) (entries []mdEntry, bad []mdBad) {
	state, termCol, defCol := tableNone, 0, 0
	for n, line := range strings.Split(text, "\n") {
		n++
		line = strings.TrimRight(strings.Map(mdBlank, line), " ")
		if !strings.HasPrefix(line, "|") {
			state = tableNone
			continue
		}
		cells := splitRow(line)
		switch state {
		case tableNone:
			state = tableSkip
			if termCol, defCol = headerColumn(cells, termHeads), headerColumn(cells, defHeads); termCol >= 0 && defCol >= 0 {
				state = tableHeader
			}
		case tableHeader:
			state = tableRows
			if !reSeparator.MatchString(line) {
				state = tableSkip
				bad = append(bad, mdBad{n, line})
			}
		case tableRows:
			if len(cells) <= max(termCol, defCol) {
				bad = append(bad, mdBad{n, line})
			} else if e, ok := termEntry(strings.ReplaceAll(cells[termCol], "**", ""), cells[defCol]); ok {
				e.line = n
				entries = append(entries, e)
			} else {
				bad = append(bad, mdBad{n, line})
			}
		}
	}
	return entries, bad
}

// splitRow is the cells of a table row, trimmed; `\|` is a pipe inside a cell.
func splitRow(line string) []string {
	line = strings.ReplaceAll(line, `\|`, "\x00") // mdBlank removed every NUL before
	cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|"), "|")
	for i, c := range cells {
		cells[i] = strings.TrimSpace(strings.ReplaceAll(c, "\x00", "|"))
	}
	return cells
}

// headerColumn is the index of the first cell that names one of heads, -1 when none does.
func headerColumn(cells, heads []string) int {
	for i, c := range cells {
		if slices.Contains(heads, strings.ToLower(strings.Trim(c, "*`"))) {
			return i
		}
	}
	return -1
}

// termEntry is the entry of a term cell and its definition: backticks around the cell are
// dropped. ok is false when the term or the definition is empty.
func termEntry(term, definition string) (e mdEntry, ok bool) {
	term = strings.TrimSpace(term)
	if len(term) > 2 && strings.HasPrefix(term, "`") && strings.HasSuffix(term, "`") {
		term = term[1 : len(term)-1]
	}
	if term == "" || definition == "" {
		return e, false
	}
	e.name = term
	e.setDefinition(definition)
	return e, true
}

// parseLinked reads a linked file. A `- ` line after the frontmatter that does not parse is
// returned as mdBad, and so is an indented line that continues an entry (one entry is one line).
// An indented line in running text is no entry.
func parseLinked(text string) (entries []mdEntry, bad []mdBad) {
	lines := strings.Split(text, "\n")
	start := 0
	if strings.TrimSpace(lines[0]) == "---" {
		start = len(lines) // an unclosed frontmatter swallows the file
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				start = i + 1
				break
			}
		}
	}
	inEntry := false // the previous non-blank line is an entry line or follows one
	for i := start; i < len(lines); i++ {
		line := strings.Map(mdBlank, lines[i])
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e mdEntry
		ok := false
		switch {
		case line[0] == ' ' || line[0] == '\t':
			if !inEntry {
				continue
			}
		case !strings.HasPrefix(line, "- "):
			inEntry = false
			continue
		default:
			inEntry = true
			name, body, link := "", "", ""
			if m := reLinked.FindStringSubmatch(line); m != nil {
				name, body = m[1], m[2]
			} else if m := reLabelled.FindStringSubmatch(line); m != nil {
				name, link, body = m[1], m[2], m[3]
			}
			if name != "" {
				if at := reLink.FindStringSubmatchIndex(body); at != nil {
					body, link = body[:at[0]], body[at[2]:at[3]]
				}
				if e, ok = termEntry(name, strings.TrimSpace(body)); ok {
					e.link = link
				}
			}
		}
		if !ok {
			bad = append(bad, mdBad{i + 1, line})
			continue
		}
		e.line = i + 1
		entries = append(entries, e)
	}
	return entries, bad
}

// mdLost is an entry that another shape than the one the file is read in finds.
type mdLost struct {
	line        int
	name, shape string
}

// parseMarkdown reads the file in the shape that finds most entries (bullets, table, linked in
// that order on a tie; with no entry in any shape, the one with most unreadable lines). The
// entries that the other shapes find are returned as lost: they are no entries of this reading.
// CRLF line ends read as LF.
func parseMarkdown(text string) (shape string, entries []mdEntry, bad []mdBad, lost []mdLost) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	type reading struct {
		shape   string
		entries []mdEntry
		bad     []mdBad
	}
	var readings []reading
	for _, c := range []struct {
		shape string
		parse func(string) ([]mdEntry, []mdBad)
	}{{ShapeBullets, parseBullets}, {ShapeTable, parseTable}, {ShapeLinked, parseLinked}} {
		e, b := c.parse(text)
		readings = append(readings, reading{c.shape, e, b})
	}
	best := 0
	for i, r := range readings {
		if len(r.entries) > len(readings[best].entries) || (len(r.entries) == 0 && len(readings[best].entries) == 0 && len(r.bad) > len(readings[best].bad)) {
			best = i
		}
	}
	for i, r := range readings {
		if i != best {
			for _, e := range r.entries {
				lost = append(lost, mdLost{e.line, e.name, r.shape})
			}
		}
	}
	r := readings[best]
	// The unreadable lines of the zones of a shape that lost show too (bullets zone, zone table); the
	// linked zone is every `- ` line and stays out. A line that the chosen shape reads or reports,
	// or that another shape reads as an entry, is reported once, as that.
	bad = slices.Clone(r.bad)
	for i, o := range readings {
		if i == best || o.shape == ShapeLinked {
			continue
		}
		for _, b := range o.bad {
			if !slices.ContainsFunc(bad, func(x mdBad) bool { return x.line == b.line }) &&
				!slices.ContainsFunc(r.entries, func(e mdEntry) bool { return e.line == b.line }) {
				bad = append(bad, b)
			}
		}
	}
	bad = slices.DeleteFunc(bad, func(b mdBad) bool {
		return slices.ContainsFunc(lost, func(l mdLost) bool { return l.line == b.line })
	})
	slices.SortFunc(bad, func(a, b mdBad) int { return a.line - b.line })
	return r.shape, r.entries, bad, lost
}
