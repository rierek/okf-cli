package theme

import (
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// StatusTones is the tone of each glossary status; the TUI cards and the CLI text answer share it.
var StatusTones = map[string]string{"approved": "green", "draft": "yellow", "removed": "overlay0"}

// active is the palette Apply put in force.
var active Palette

// ToneColor is the colour of a tone of the active flavour: accent tones through accentColor (the
// 256-colour mapping), the grey overlay0 as plain hex.
func ToneColor(tone string) lipgloss.Color {
	if tone == "overlay0" {
		return lipgloss.Color(active.Hex(tone))
	}
	return accentColor(active.Hex(tone))
}

// minContrast is the WCAG contrast ratio of readable text, which a badge label keeps on its tone.
const minContrast = 4.5

// ToneBadge is the style of a label on a background of the tone: Base as the text colour when that
// reads on the tone (every dark flavour), else black or white, whichever contrasts more (latte,
// whose tones sit mid-way between its Base and its Text).
func ToneBadge(tone string) lipgloss.Style {
	bg := active.Hex(tone)
	fg := active.Hex("base")
	if contrast(bg, fg) < minContrast {
		fg = "#ffffff"
		if contrast(bg, "#000000") > contrast(bg, fg) {
			fg = "#000000"
		}
	}
	return lipgloss.NewStyle().Bold(true).Background(ToneColor(tone)).Foreground(lipgloss.Color(fg))
}

// contrast is the WCAG contrast ratio of two #rrggbb colours.
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(hex string) float64 {
	v, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	lin := func(c uint64) float64 {
		f := float64(c) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(v>>16&0xff) + 0.7152*lin(v>>8&0xff) + 0.0722*lin(v&0xff)
}

// latteText are darker shades of the latte tones for text: green and yellow sit at 3:1 and 2.3:1 on
// the latte Base. Dark flavours keep their tones, and so does every background use (ToneBadge).
var latteText = map[string]string{"green": "#26701a", "yellow": "#8a6500"}

// textHex is the #rrggbb of a tone as text on the Base of the active flavour.
func textHex(tone string) string {
	if hex, ok := latteText[tone]; ok && active.Name == "latte" {
		return hex
	}
	return active.Hex(tone)
}

// ToneText is the colour of a tone as text on the Base of the active flavour: ToneColor, except that
// latte darkens green and yellow until they read.
func ToneText(tone string) lipgloss.Color {
	if tone == "overlay0" {
		return ToneColor(tone)
	}
	return accentColor(textHex(tone))
}
