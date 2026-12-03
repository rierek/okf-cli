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

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// statusColours are the Catppuccin Mocha colours of the statuses; the CLI paints them the same.
var statusColours = map[string]lipgloss.Color{
	glossary.StatusApproved: "#a6e3a1",
	glossary.StatusDraft:    "#fab387",
	"removed":               "#6c7086",
}

// pill is a coloured "● name".
func pill(name string, col lipgloss.Color) string {
	return lipgloss.NewStyle().Foreground(col).Render("● " + name)
}

// statusPill is the pill of a status; an unknown status takes the hashed colour of its name.
func statusPill(status string) string {
	if col, ok := statusColours[status]; ok {
		return pill(status, col)
	}
	return tagSwatch(status)
}

// tagSwatch is a pill in a colour hashed from the name (stable across renders and runs).
func tagSwatch(name string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	pal := []lipgloss.Color{theme.Mauve, theme.Peach, theme.Green, theme.Blue, theme.Teal, theme.Yellow, theme.Pink, theme.Sapphire}
	return pill(name, pal[h.Sum32()%uint32(len(pal))])
}

// kindColour is the colour of a kind: project, collection, term and reference.
func kindColour(kind string) lipgloss.Color {
	switch kind {
	case "project":
		return theme.Mauve
	case "collection":
		return theme.Blue
	case "reference":
		return theme.Pink
	}
	return theme.Teal // term
}

// kindBadge is the badge of a node in the top right of the detail pane, "" for a node that is no
// project, collection, term or reference.
func (m model) kindBadge(n *gnode) string {
	kind := ""
	switch n.kind {
	case nodeRoot:
		kind = "project"
	case nodeCollection:
		kind = "collection"
	case nodeColRef:
		kind = "reference"
	case nodeTerm:
		kind = "term"
		if n.ref != nil {
			kind = "reference"
		}
	default:
		return ""
	}
	return lipgloss.NewStyle().Bold(true).Background(kindColour(kind)).Foreground(theme.Base).Render(" " + kind + " ")
}

// boxTopBorderBadge is boxTopBorder with the styled badge right before the corner.
func boxTopBorderBadge(label, badge string, width int, frame lipgloss.Style) string {
	if badge == "" {
		return boxTopBorder(label, width, frame)
	}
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
