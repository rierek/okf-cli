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
