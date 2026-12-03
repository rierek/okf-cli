// The look of the glossary detail pane: the kind badge in the top border and the pills for status,
// kind, aliases and collections. tagSwatch and its palette are copied from lif
// internal/tui/render_shared.go (tagChipPalette, tagSwatch) at commit 2056715: a pill is a "● name"
// in a colour; the colour of a free name comes from its hash.

package tui

import (
	"hash/fnv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// pill is a "● name": the dot in the tone, the name in the tone where that reads on the base of the
// flavour (theme.ToneText).
func pill(tone, name string) string {
	return lipgloss.NewStyle().Foreground(theme.ToneColor(tone)).Render("● ") + lipgloss.NewStyle().Foreground(theme.ToneText(tone)).Render(name)
}

// statusPill is the pill of a status; an unknown status takes the hashed tone of its name.
func statusPill(status string) string {
	if tone, ok := theme.StatusTones[status]; ok {
		return pill(tone, status)
	}
	return tagSwatch(status)
}

// tagSwatch is a pill in a tone hashed from the name (stable across renders and runs).
func tagSwatch(name string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	tones := []string{"mauve", "peach", "green", "blue", "teal", "yellow", "pink", "sapphire"}
	return pill(tones[h.Sum32()%uint32(len(tones))], name)
}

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

// kindBadge is the label of a kind on its tone, for the top right of the detail pane.
func kindBadge(kind string) string {
	return theme.ToneBadge(kindTone(kind)).Render(" " + kind + " ")
}

// boxTopBorderBadge is boxTopBorder with the styled, non-empty badge right before the corner.
func boxTopBorderBadge(label, badge string, width int, frame lipgloss.Style) string {
	badgeW := ansi.StringWidth(badge)
	labelText := clampVisible(label, max(width-badgeW-9, 0))
	labelSeg := frame.Render("─ ") + lipgloss.NewStyle().Foreground(theme.Subtext).Render(labelText) + frame.Render(" ")
	fill := width - 2 - (2 + ansi.StringWidth(labelText) + 1) - (1 + badgeW + 2)
	return frame.Render("╭") + labelSeg + frame.Render(borderDashes(fill)+" ") + badge + frame.Render(" ─╮")
}

// pillField is `label  pill pill …` in detailField's columns; the pills wrap at w. No pill shows
// as a dash.
func pillField(label string, pills []string, w int) []string {
	if len(pills) == 0 {
		return detailField(label, "-", w)
	}
	var lines []string
	line := ""
	for _, p := range pills {
		if line != "" && ansi.StringWidth(line)+2+ansi.StringWidth(p) > max(w-detailLabelW, 1) {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += "  "
		}
		line += p
	}
	lines = append(lines, line)
	for i, l := range lines {
		head := strings.Repeat(" ", detailLabelW)
		if i == 0 {
			head = theme.Muted.Render(label + strings.Repeat(" ", detailLabelW-len(label)))
		}
		lines[i] = head + l
	}
	return lines
}

// pillsOf are the pills of the names, as paint makes each; an empty name makes none.
func pillsOf(paint func(string) string, names ...string) []string {
	var out []string
	for _, n := range names {
		if n != "" {
			out = append(out, paint(n))
		}
	}
	return out
}
