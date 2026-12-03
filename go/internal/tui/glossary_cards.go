// The detail pane of the glossary view as cards, after the lif detail view: a head card `Name ·
// Handle` with the kind badge in its top border, rows of short fields, then text cards. Every node
// kind shows only its own fields. Values are coloured text, several values in a row card join with
// " · ", a text card holds one value per line.

package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// cardStackW is the card width below which the cards of a row stack one per line.
const cardStackW = 80

// valueSep joins several values in a row card.
const valueSep = " · "

// kindTone is the tone of a kind: project, collection, term and reference.
func kindTone(kind string) string {
	switch kind {
	case "project":
		return "mauve"
	case "collection":
		return "blue"
	case "reference":
		return "pink"
	}
	return "teal" // term
}

// badgeKind is the kind a node shows as its badge, "" for a node that is no project, collection,
// term or reference.
func badgeKind(n *gnode) string {
	switch n.kind {
	case nodeRoot:
		return "project"
	case nodeCollection:
		return "collection"
	case nodeColRef:
		return "reference"
	case nodeTerm:
		if n.ref != nil {
			return "reference"
		}
		return "term"
	}
	return ""
}

// kindBadge is the label of a kind on its tone, for the top right of the head card.
func kindBadge(kind string) string {
	return theme.ToneBadge(kindTone(kind)).Render(" " + kind + " ")
}

// boxTopBorderBadge is boxTopBorder with the styled, non-empty badge right before the corner; a
// border too narrow for the badge is plain boxTopBorder.
func boxTopBorderBadge(label, badge string, width int, frame lipgloss.Style) string {
	badgeW := ansi.StringWidth(badge)
	if width < badgeW+9 {
		return boxTopBorder(label, width, frame)
	}
	labelText := clampVisible(label, max(width-badgeW-9, 0))
	labelSeg := frame.Render("─ ") + lipgloss.NewStyle().Foreground(theme.Subtext).Render(labelText) + frame.Render(" ")
	fill := width - 2 - (2 + ansi.StringWidth(labelText) + 1) - (1 + badgeW + 2)
	return frame.Render("╭") + labelSeg + frame.Render(borderDashes(fill)+" ") + badge + frame.Render(" ─╮")
}

// statusText is a status in the colour of its tone; an unknown status stays plain.
func statusText(status string) string {
	tone, ok := theme.StatusTones[status]
	if !ok {
		return orDash(status)
	}
	return lipgloss.NewStyle().Foreground(theme.ToneText(tone)).Render(status)
}

// indirectSuffix marks a membership that is no direct one in the Collections line, in plain text so
// that it reads without colour.
const indirectSuffix = " (indirect)"

// memberIDs are the IDs under which an own collection lists the term of n: an own term reference to
// it, and the term itself when it is an own term.
func (m model) memberIDs(n *gnode) []string {
	ids := make([]string, 0, len(n.refs)+1)
	for _, r := range n.refs {
		ids = append(ids, r.ID)
	}
	if n.reg == m.gloss.set.Own {
		ids = append(ids, n.rec.ID)
	}
	return ids
}

// indirectMark is indirectSuffix, muted, for a collection (or collection reference) c that holds the
// term only through a nested collection, a parent or a collection reference, "" for a collection that
// lists one of ids as a member: the memberships the `o` editor of the Collections line changes.
func indirectMark(c *glossary.Record, ids []string) string {
	if c.Kind == glossary.KindCollection && slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(c.Members, id) }) {
		return ""
	}
	return theme.Muted.Render(indirectSuffix)
}

// card is one card of the pane: its label in the top border and its content lines.
type card struct {
	label string
	lines []string
}

// glossaryCards are the lines of the cards of the node under the cursor, each exactly w cells wide,
// for a pane h lines high: the description is cut to the lines the other cards leave.
func (m model) glossaryCards(w, h int) []string {
	n := m.gloss.focused()
	if n == nil {
		return strings.Split(panelBox("Glossary", theme.Muted.Render("(nothing selected)"), w), "\n")
	}
	inner := max(w, 8) - 4
	head, rows, before, desc, after := m.nodeCards(n, inner)
	hot := m.cardKeys(n)
	out := strings.Split(m.headCard(n, head, w), "\n")
	for _, r := range rows {
		out = append(out, rowCards(r, hot, w)...)
	}
	for _, c := range before {
		out = append(out, c.box(hot, w)...)
	}
	var tail []string
	for _, c := range after {
		tail = append(tail, c.box(hot, w)...)
	}
	if desc != nil {
		// cut only when the other cards fit: else the pane scrolls anyway and the text stays whole
		if rest := h - len(out) - len(tail) - 2; rest >= 1 {
			desc.lines = cutLines(desc.lines, rest, inner)
		}
		out = append(out, desc.box(hot, w)...)
	}
	return append(out, tail...)
}

// box is the card in w cells as lines, its keys from hot by the label before a count (`References
// · 2`); its height follows its content, so the keys go into the top border (R5).
func (c card) box(hot map[string]string, w int) []string {
	name, _, _ := strings.Cut(c.label, valueSep)
	return strings.Split(panelBoxWith(boxTopBorderHotkey(c.label, hot[name], max(w, 8), cardFrame()), "", strings.Join(c.lines, "\n"), w), "\n")
}

// cutLines keeps at most n lines (n ≥ 1); a cut text ends in "…" within w cells.
func cutLines(lines []string, n, w int) []string {
	if len(lines) <= n {
		return lines
	}
	lines = slices.Clone(lines[:n])
	lines[n-1] = ansi.Truncate(lines[n-1], w-1, "") + "…"
	return lines
}

// headCard is `Name · Handle` with the kind badge; the handle goes to a line of its own when both do
// not fit on one, and a line still too long ends in "…".
func (m model) headCard(n *gnode, handle string, w int) string {
	w = max(w, 8)
	content := theme.Header.Render(truncate(n.label, w-4))
	if handle != "" {
		if ansi.StringWidth(n.label+valueSep+handle) <= w-4 {
			content += valueSep + handle
		} else {
			content += "\n" + truncate(handle, w-4)
		}
	}
	const label = "Name · Handle"
	if kind := badgeKind(n); kind != "" {
		return panelBoxWith(boxTopBorderBadge(label, kindBadge(kind), w, cardFrame()), "", content, w)
	}
	return panelBox(label, content, w)
}

// rowCards draws cells as one row of single-line cards in w cells; below cardStackW the cards stack
// one per line. keys maps the label of an editable cell to its key.
func rowCards(cells []gridCell, keys map[string]string, w int) []string {
	if w < cardStackW {
		var out []string
		for _, c := range cells {
			out = append(out, strings.Split(cellCard(c, keys[c.label], w), "\n")...)
		}
		return out
	}
	widths := gridColWidths(len(cells), w)
	boxes := make([]string, 0, 2*len(cells))
	for i, c := range cells {
		if i > 0 {
			boxes = append(boxes, " \n \n ")
		}
		boxes = append(boxes, cellCard(c, keys[c.label], widths[i]))
	}
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, boxes...), "\n")
}

// menuCards are the cards whose key opens a value menu: only they end in a dropdown arrow.
var menuCards = []string{"Status", "Language-neutral"}

// cellCard is one single-line card of a row in w cells. An editable cell has a fixed height, so its
// key goes into the bottom border (R5); a cell with a value menu ends its value line in ▾.
func cellCard(c gridCell, key string, w int) string {
	w = max(w, 8)
	if key == "" {
		return panelBox(c.label, truncate(c.value, w-4), w)
	}
	content := truncate(c.value, w-4)
	if slices.Contains(menuCards, c.label) {
		val := truncate(c.value, w-6)
		content = val + strings.Repeat(" ", max(w-6-ansi.StringWidth(val), 0)) + " " + theme.Chevron.Render("▾")
	}
	frame := cardFrame()
	return panelBoxWith(boxTopBorder(c.label, w, frame), boxBottomBorder(key, w, frame), content, w)
}

// textCard is a card of wrapped text; no text shows as a dash.
func textCard(label, text string, w int) card {
	if text == "" {
		return card{label, []string{"-"}}
	}
	return card{label, strings.Split(wrapText(text, w), "\n")}
}

// listCard is a card of one value per line at text width w; a longer value ends in "…", no value
// shows as a dash.
func listCard(label string, values []string, w int) card {
	if len(values) == 0 {
		return card{label, []string{"-"}}
	}
	lines := make([]string, len(values))
	for i, v := range values {
		lines[i] = truncate(v, w)
	}
	return card{label, lines}
}

// fieldsCard is a card of labelled fields at text width w, one value per line under a label column
// as wide as the longest label; a field without values shows a dash.
func fieldsCard(label string, w int, fields ...field) card {
	labelW := 0
	for _, f := range fields {
		labelW = max(labelW, len(f.label)+2)
	}
	var lines []string
	for _, f := range fields {
		if len(f.values) == 0 {
			f.values = []string{"-"}
		}
		head := theme.Muted.Render(f.label + strings.Repeat(" ", labelW-len(f.label)))
		for _, v := range f.values {
			for _, l := range strings.Split(wrapText(v, max(w-labelW, 1)), "\n") {
				lines = append(lines, head+l)
				head = strings.Repeat(" ", labelW)
			}
		}
	}
	return card{label, lines}
}

// field is one labelled field of fieldsCard.
type field struct {
	label  string
	values []string
}

// nodeCards are the cards of node n at text width w: the handle of the head card, the row cards, the
// cards before the description, the description, the cards after it.
func (m model) nodeCards(n *gnode, w int) (handle string, rows [][]gridCell, before []card, desc *card, after []card) {
	set := m.gloss.set
	switch n.kind {
	case nodeRoot:
		own := set.Own
		rows = [][]gridCell{{
			{"Terms", fmt.Sprint(own.Count(glossary.KindTerm))},
			{"Collections", fmt.Sprint(own.Count(glossary.KindCollection))},
			{"References", fmt.Sprintf("%d term%s%d collection", own.Count(glossary.KindTermRef), valueSep, own.Count(glossary.KindColRef))},
		}}
		before = []card{fieldsCard("Register", w,
			field{"file", nonEmpty(own.File)},
			field{"registers", scopesOf(set.Others)},
			field{"notes", append(slices.Clone(own.Notes), set.Notes...)},
		)}
		return "", rows, before, nil, nil // the name of the project is its scope, its handle
	case nodeHierarchy:
		return "", nil, []card{textCard("Terms", "every term of the register by its parents, term references included", w)}, nil, nil
	case nodeNote:
		return "", nil, []card{textCard("Note", n.label, w)}, nil, nil
	case nodeCollection:
		return m.collectionCards(n, w)
	case nodeColRef:
		return m.colRefCards(n, w)
	}
	return m.termCards(n, w)
}

// nonEmpty is the one value s, none for an empty s.
func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

// collectionCards are the cards of an own collection: form and terms, summary, description, members.
func (m model) collectionCards(n *gnode, w int) (string, [][]gridCell, []card, *card, []card) {
	own := m.gloss.set.Own
	var members []string
	for _, id := range n.rec.Members {
		if shown, ok := own.Pointer(id); ok {
			members = append(members, shown)
		}
	}
	rows := [][]gridCell{{{"Form", orDash(n.rec.Form)}, {"Terms", fmt.Sprint(n.count)}}}
	desc := textCard("Description", n.rec.Description, w)
	return own.HandleOf(n.rec) + "#" + n.rec.ID, rows, []card{textCard("Summary", n.rec.Summary, w)}, &desc,
		[]card{listCard("Members", members, w)}
}

// colRefCards are the cards of a collection reference: the terms it brings, and its origin and write
// lock from the register the reference finally ends in (Set.CollectionOrigin), not from the text of
// its target.
func (m model) colRefCards(n *gnode, w int) (string, [][]gridCell, []card, *card, []card) {
	set := m.gloss.set
	origin := []field{{"target", nonEmpty(n.rec.Target)}}
	target, reg, missing := set.CollectionOrigin(n.rec)
	switch {
	case missing != "":
		origin = append(origin, field{"origin", []string{"register " + missing + " is not available"}})
	case target == nil:
		origin = append(origin, field{"origin", []string{"no such collection, or the chain loops"}})
	case reg == set.Own:
		origin = append(origin, field{"origin", []string{"this project"}})
	default:
		word, _ := set.Origin(target, true)
		origin = append(origin,
			field{"origin", []string{word + valueSep + "project " + reg.Scope}},
			field{"write lock", []string{"read-only: the collection belongs to project " + reg.Scope + ", change it there"}})
	}
	rows := [][]gridCell{{{"Terms", fmt.Sprint(n.count)}}}
	return set.Own.HandleOf(n.rec) + "#" + n.rec.ID, rows, nil, nil, []card{fieldsCard("Origin", w, origin...)}
}

// termCards are the cards of a term: status, language-neutral and part of; aliases and avoid; the
// summary and the description; the relations; the references; for a term of another register its
// origin and write lock. A term that shows through a term reference heads with `reference to
// <handle>`.
func (m model) termCards(n *gnode, w int) (string, [][]gridCell, []card, *card, []card) {
	set := m.gloss.set
	rec, reg := n.rec, n.reg
	handle := reg.HandleOf(rec) + "#" + rec.ID
	if n.ref != nil {
		handle = "reference to " + handle
	}
	aliases := make([]string, len(rec.Aliases))
	for i, a := range rec.Aliases {
		aliases[i] = a.Name
		if a.Lang != "" {
			aliases[i] += " (" + a.Lang + ")"
		}
	}
	var cols, colLines []string
	ids := m.memberIDs(n)
	for _, c := range m.gloss.holds[tkey(reg, rec)] {
		cols = append(cols, c.Name)
		colLines = append(colLines, c.Name+indirectMark(c, ids))
	}
	partOf := "-"
	if len(cols) > 0 {
		partOf = fmt.Sprint(len(cols)) + valueSep + cols[0]
	}
	neutral := "no"
	if rec.LanguageNeutral {
		neutral = "yes"
	}
	rows := [][]gridCell{
		{{"Status", statusText(rec.Status)}, {"Language-neutral", neutral}, {"Part of", partOf}},
		{{"Aliases", orDash(strings.Join(aliases, valueSep))}, {"Avoid", orDash(strings.Join(rec.Avoid, valueSep))}},
	}

	relations := []field{{"Parents", m.parentNames(rec)}}
	if reg != set.Own {
		relations = []field{{"Children", m.ownChildren(n.refs)}}
	}
	relations = append(relations, field{"Collections", colLines})
	if n.inherited {
		relations = append(relations, field{"membership", []string{m.gloss.inheritedText()}})
	}
	refs := make([]string, len(rec.References))
	for i, r := range rec.References {
		refs[i] = r.Target + "  " + theme.Muted.Render(r.Type)
	}
	refLabel := "References"
	if len(refs) > 0 {
		refLabel += valueSep + fmt.Sprint(len(refs))
	}
	after := []card{fieldsCard("Relations", w, relations...), listCard(refLabel, refs, w)}
	if reg != set.Own {
		origin := []field{
			{"origin", []string{n.origin + valueSep + "project " + reg.Scope}},
			{"write lock", []string{"read-only: the term belongs to project " + reg.Scope + ", change it there"}},
		}
		if n.ref != nil {
			origin = append(origin, field{"via", []string{"term reference " + n.ref.ID + ", reach " + orDash(n.ref.Reach)}})
		}
		if n.via != "" {
			origin = append(origin, field{"stands under", []string{"collection reference " + n.via}})
		}
		after = append(after, fieldsCard("Origin", w, origin...))
	}
	desc := textCard("Description", rec.Description, w)
	return handle, rows, []card{textCard("Summary", rec.Summary, w)}, &desc, after
}
