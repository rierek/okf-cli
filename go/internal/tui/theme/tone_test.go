package theme

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// Every badge of every flavour reads: its text colour reaches 4.5:1 on the tone, and the tone text
// of a pill reads on the base of the flavour.
func TestToneBadgeAndToneTextReadOnEveryFlavour(t *testing.T) {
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
		for _, tone := range []string{"green", "peach", "teal", "blue"} {
			col := ToneText(tone)
			hex := string(col)
			if col == ToneColor(tone) {
				hex = p.Hex(tone)
			} else if col != Text {
				t.Fatalf("%s tone text %s = %q, want the tone or Text", name, tone, col)
			}
			if got := contrast(hex, p.Hex("base")); got < minContrast {
				t.Errorf("%s tone text %s: contrast %.2f on base, want at least %.1f", name, tone, got, minContrast)
			}
		}
	}
}
