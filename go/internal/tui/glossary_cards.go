// The preview pane of the glossary view as cards, after the lif detail view: a head card `Name ·
// Handle` with the kind badge in its top border, rows of short fields, then text cards (the
// primitives are in cards.go). Every node kind shows only its own fields. Values are coloured text,
// several values in a row card join with " · ", a text card holds one value per line.

package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// menuCards are the cells of an own term whose key opens a value menu: only they end in a dropdown arrow.
var menuCards = []string{"Status", "Language-neutral"}

// kindTone is the tone of a kind: project, collection, term and reference.
func kindTone(kind string) string {
	switch kind {
	case "project":
		return "mauve"
	case "collection":
		return "blue"
	case "reference", "inher. ref":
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
		switch {
		case n.inherited && n.ref != nil:
			return "inher. ref"
		case n.inherited:
			return "inher. term"
		case n.ref != nil:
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

// statusText is a status in the colour of its tone; an unknown status stays plain.
func statusText(status string) string {
	tone, ok := theme.StatusTones[status]
	if !ok {
		return orDash(status)
	}
	return lipgloss.NewStyle().Foreground(theme.ToneText(tone)).Render(status)
}

// inheritedSuffix marks a membership that is no direct one in the Collections line, in plain text so
// that it reads without colour.
const inheritedSuffix = " (inherited)"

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

// inheritedMark is inheritedSuffix in the Label style, for a collection (or collection reference) c that holds the
// term only through a nested collection, a parent or a collection reference, "" for a collection that
// lists one of ids as a member: the memberships the `o` editor of the Collections line changes.
func inheritedMark(c *glossary.Record, ids []string) string {
	if c.Kind == glossary.KindCollection && slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(c.Members, id) }) {
		return ""
	}
	return theme.Label.Render(inheritedSuffix)
}

// glossaryCards are the lines of the cards of the node under the cursor, each exactly w cells wide,
// for a pane h lines high: the description is cut to the lines the other cards leave.
func (m model) glossaryCards(w, h int) []string {
	lines, _ := m.cardLines(w, h)
	return lines
}

// cardLines are the lines of glossaryCards and the first line of each card by the name of its label
// (the label before a count); the cards of a row share the line of the row.
func (m model) cardLines(w, h int) (lines []string, tops map[string]int) {
	n := m.gloss.focused()
	if n == nil {
		return []string{theme.Label.Render("(nothing selected)")}, nil
	}
	inner := max(w, 8) - 4
	head, rows, before, desc, after := m.nodeCards(n, inner)
	hot := m.cardKeys(n)
	marks := cellMarks{keys: hot, notes: m.cardNotes(n), menus: menuCards}
	focus := m.focusedCard()
	tops = map[string]int{}
	out := strings.Split(m.headCard(n, head, w), "\n")
	for _, r := range rows {
		for i, c := range r {
			tops[c.label] = len(out)
			if w < cardStackW { // stacked: one card of three lines below the other
				tops[c.label] += 3 * i
			}
		}
		out = append(out, rowCards(r, marks, focus, w)...)
	}
	add := func(c card, box []string) {
		tops[cardName(c.label)] = len(out)
		out = append(out, box...)
	}
	for _, c := range before {
		add(c, c.box(hot, focus, w))
	}
	tail := make([][]string, len(after))
	tailLen := 0
	for i, c := range after {
		tail[i] = c.box(hot, focus, w)
		tailLen += len(tail[i])
	}
	if desc != nil {
		// cut only when the other cards fit: else the pane scrolls anyway and the text stays whole
		if rest := h - len(out) - tailLen - 2; rest >= 1 {
			desc.lines = cutLines(desc.lines, rest, inner)
		}
		add(*desc, desc.box(hot, focus, w))
	}
	for i, c := range after {
		add(c, tail[i])
	}
	return out, tops
}

// focusedCard is the card of the focused card field; zero while the Preview pane has no focus.
func (m model) focusedCard() cardFocus {
	if m.focus != focusDetail {
		return cardFocus{}
	}
	return cardOf(m.gloss.field)
}

// cardOf is the card of the card field named field.
func cardOf(field string) cardFocus {
	for _, f := range cardFields() {
		if f.field == field {
			c := cardFocus{label: f.label}
			if f.label == "Relations" {
				c.sub = strings.ToUpper(f.field[:1]) + f.field[1:]
			}
			return c
		}
	}
	return cardFocus{}
}

// revealField scrolls the Preview pane so that the card of the focused field shows (KEY-26).
func (m model) revealField() model {
	cw, ch := m.glossaryDetailSize()
	lines, tops := m.cardLines(cw, ch)
	top, ok := tops[cardOf(m.gloss.field).label]
	if !ok {
		return m
	}
	if top < m.gloss.scroll || top > m.gloss.scroll+ch-3 {
		m.gloss.scroll = min(top, max(len(lines)-ch, 0))
	}
	return m
}

// headCard is the head card of node n: `Name · Handle` with the kind badge. R and O (rename, open in
// its project) show as keys in its bottom border when they act on n, wherever the focus is.
func (m model) headCard(n *gnode, handle string, w int) string {
	badge := ""
	if kind := badgeKind(n); kind != "" {
		badge = kindBadge(kind)
	}
	var hot []string
	if m.renamable(n) {
		hot = append(hot, keys.GlossaryRename.Help().Key)
	}
	if _, _, ok := m.jumpTarget(n); ok {
		hot = append(hot, keys.GlossaryJump.Help().Key)
	}
	return headBox(n.label, handle, "Name · Handle", badge, strings.Join(hot, " "), w)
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

// colRefCards are the cards of a collection reference: the terms it brings, and its origin from the
// register the reference finally ends in (Set.CollectionOrigin), not from the text of its target.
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
		origin = append(origin, field{"origin", []string{word + valueSep + "project " + reg.Scope}})
	}
	rows := [][]gridCell{{{"Terms", fmt.Sprint(n.count)}}}
	return set.Own.HandleOf(n.rec) + "#" + n.rec.ID, rows, nil, nil, []card{fieldsCard("Origin", w, origin...)}
}

// termCards are the cards of a term: status and language-neutral; aliases and avoid; the summary
// and the description; the relations; the references; for a term of another register its origin.
// A term that shows through a term reference heads with `reference to <handle>`.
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
	var colLines []string
	ids := m.memberIDs(n)
	for _, c := range m.gloss.holds[tkey(reg, rec)] {
		colLines = append(colLines, c.Name+inheritedMark(c, ids))
	}
	neutral := "no"
	if rec.LanguageNeutral {
		neutral = "yes"
	}
	rows := [][]gridCell{
		{{"Status", statusText(rec.Status)}, {"Language-neutral", neutral}},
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
		refs[i] = r.Target + "  " + theme.Label.Render(r.Type)
	}
	refLabel := "References"
	if len(refs) > 0 {
		refLabel += valueSep + fmt.Sprint(len(refs))
	}
	after := []card{fieldsCard("Relations", w, relations...), listCard(refLabel, refs, w)}
	if reg != set.Own {
		origin := []field{{"origin", []string{n.origin + valueSep + "project " + reg.Scope}}}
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

// lockReason says why node n cannot be edited here, for the title of the Preview pane; "" for a node
// with nothing to say.
func (m model) lockReason(n *gnode) string {
	if n == nil {
		return ""
	}
	switch n.kind {
	case nodeTerm:
		if n.reg != m.gloss.set.Own {
			return "read-only · term of project " + n.reg.Scope
		}
	case nodeColRef:
		return "read-only · collection reference"
	case nodeCollection:
		return "members change on each term (" + keys.GlossaryCollections.Help().Key + ")"
	}
	return ""
}

// cardNotes maps the label of a locked card of node n to the note in place of its key: the Status
// of an own approved term, which `set` cannot move; nil for any other node.
func (m model) cardNotes(n *gnode) map[string]string {
	if m.editable(n) && n.rec.Status == glossary.StatusApproved {
		return map[string]string{"Status": "approved · fixed"}
	}
	return nil
}
