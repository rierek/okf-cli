package theme

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// Every badge of every flavour reads: its text colour reaches 4.5:1 on the tone.
func TestToneBadgeReadsOnEveryFlavour(t *testing.T) {
	defer Apply(palettes["mocha"])
	for _, name := range Names {
		p := palettes[name]
		Apply(p)
		for _, tone := range []string{"mauve", "blue", "pink", "teal"} {
			style := ToneBadge(tone)
			if got := contrast(p.Hex(tone), string(style.GetForeground().(lipgloss.Color))); got < minContrast {
				t.Errorf("%s badge %s: contrast %.2f, want at least %.1f", name, tone, got, minContrast)
			}
		}
	}
}

// The status text of every flavour reads: approved (green) and draft (yellow) reach 4.5:1 on its
// Base. Only latte darkens them; the dark flavours, and the CLI that paints mocha tones from the
// palette, keep the tone.
func TestStatusTextReadsOnEveryFlavour(t *testing.T) {
	defer Apply(palettes["mocha"])
	for _, name := range Names {
		p := palettes[name]
		Apply(p)
		for _, status := range []string{"approved", "draft"} {
			tone := StatusTones[status]
			if got := contrast(textHex(tone), p.Hex("base")); got < minContrast {
				t.Errorf("%s %s text: contrast %.2f on base, want at least %.1f", name, status, got, minContrast)
			}
			if kept := textHex(tone) == p.Hex(tone); kept != (name != "latte") {
				t.Errorf("%s %s text keeps the tone: %v", name, status, kept)
			}
		}
	}
}
