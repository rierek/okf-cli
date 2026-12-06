// Copied from lif internal/tui/theme/theme.go at commit 2056715, adapted: the palette lives in
// this package, no status/type/priority colours.

// Package theme holds the Catppuccin palette and the styles derived from it.
package theme

import (
	"regexp"

	"github.com/charmbracelet/lipgloss"
)

// Palette colours. Apply fills them from a flavour; init starts with mocha so a process that never
// calls Apply still has colours.
var (
	Rosewater lipgloss.Color
	Flamingo  lipgloss.Color
	Pink      lipgloss.Color
	Mauve     lipgloss.Color // accent
	Red       lipgloss.Color
	Maroon    lipgloss.Color
	Peach     lipgloss.Color
	Yellow    lipgloss.Color
	Green     lipgloss.Color
	Teal      lipgloss.Color
	Sky       lipgloss.Color
	Sapphire  lipgloss.Color
	Blue      lipgloss.Color
	Lavender  lipgloss.Color

	Text    lipgloss.Color
	Subtext lipgloss.Color
	Overlay lipgloss.Color // input and field border
	Surface lipgloss.Color
	Base    lipgloss.Color // app and body background
)

// Hint is the colour of the placeholder of a text input. It is fixed and does not follow the
// flavour; Placeholder is its only user, every other label and hint uses Label.
const Hint = lipgloss.Color("#7c7c7c")

// Styles built from the palette above; rebuildStyles refreshes them.
var (
	Header = lipgloss.NewStyle()
	Accent = lipgloss.NewStyle()
	// BindingKey and BindingDesc render the key and the description of a key hint.
	BindingKey  = lipgloss.NewStyle()
	BindingDesc = lipgloss.NewStyle()
	Dim         = lipgloss.NewStyle()
	// Label is the style of labels, sub-labels, list meta columns and empty states.
	Label = lipgloss.NewStyle()
	// WarnText is warning text (a deprecated concept): the Warn tone, darkened on latte until it reads.
	WarnText = lipgloss.NewStyle()
	// Placeholder is the style of the placeholder of a text input, in the fixed Hint colour.
	Placeholder = lipgloss.NewStyle()
	// Chevron is the structural marker of the header.
	Chevron = lipgloss.NewStyle()
)

// Colour roles: views name a role, never a palette tone (VIS-2).
var (
	BorderFocus lipgloss.Color // border of the focused pane, box or modal
	BorderIdle  lipgloss.Color // border of an unfocused pane or box
	Warn        lipgloss.Color // warnings and stale states
	Danger      lipgloss.Color // errors, destructive dialogs and absent states (render bold for text)
	Signal      lipgloss.Color // attention marks and values that stand out
	Ok          lipgloss.Color // success and current states
	Info        lipgloss.Color // notes
)

func init() { Apply(palettes["mocha"]) }

// Apply puts the palette p in force and rebuilds every style derived from it. A user accent
// (SetAccent) does not survive: call SetAccent afterwards.
func Apply(p Palette) {
	active = p
	for c, tone := range map[*lipgloss.Color]string{
		&Rosewater: "rosewater", &Flamingo: "flamingo", &Pink: "pink", &Mauve: "mauve",
		&Red: "red", &Maroon: "maroon", &Peach: "peach", &Yellow: "yellow",
		&Green: "green", &Teal: "teal", &Sky: "sky", &Sapphire: "sapphire",
		&Blue: "blue", &Lavender: "lavender",
	} {
		*c = accentColor(p.Hex(tone))
	}
	for c, tone := range map[*lipgloss.Color]string{
		&Text: "text", &Subtext: "subtext0", &Overlay: "overlay1", &Surface: "surface1", &Base: "base",
	} {
		*c = lipgloss.Color(p.Hex(tone))
	}
	rebuildStyles()
	lipgloss.SetHasDarkBackground(p.Name != "latte")
}

func rebuildStyles() {
	Header = lipgloss.NewStyle().Bold(true).Foreground(Mauve)
	Accent = lipgloss.NewStyle().Foreground(Lavender)
	BindingKey = lipgloss.NewStyle().Foreground(Teal)
	BindingDesc = lipgloss.NewStyle().Foreground(Subtext)
	Dim = lipgloss.NewStyle().Foreground(Overlay)
	Label = lipgloss.NewStyle().Foreground(Subtext)
	Placeholder = lipgloss.NewStyle().Foreground(Hint)
	WarnText = lipgloss.NewStyle().Foreground(ToneText("yellow"))
	Chevron = lipgloss.NewStyle().Foreground(Peach)
	BorderFocus, BorderIdle, Warn, Danger, Signal = Mauve, Overlay, Yellow, Red, Peach
	Ok, Info = Green, Blue
}

// HexColor matches a #rrggbb accent.
var HexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// SetAccent overrides the accent style (cursor, header) with a user colour. Anything but #rrggbb
// is a no-op: the built-in accent stays.
func SetAccent(hex string) {
	if !HexColor.MatchString(hex) {
		return
	}
	c := accentColor(hex)
	Accent = lipgloss.NewStyle().Foreground(c)
	Header = lipgloss.NewStyle().Bold(true).Foreground(c)
}
