package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// A label or a badge too wide for the top border ends in "…" and the border keeps its width: no
// text is cut without a mark.
func TestCardBorderMarksWhatItCuts(t *testing.T) {
	badge := theme.ToneBadge("sky").Render(" a-very-long-type-name ")
	for _, w := range []int{40, 30, 20, 14, 12, 10} {
		top := boxTopBorderBadge("Title · Bundle", badge, w, cardFrame())
		if got := ansi.StringWidth(top); got != w {
			t.Errorf("width %d: badge border is %d cells", w, got)
		}
	}
	if top := ansi.Strip(boxTopBorderBadge("Title · Bundle", badge, 20, cardFrame())); !strings.Contains(top, "…") {
		t.Errorf("narrow border %q cuts the badge without a mark", top)
	}
	if top := ansi.Strip(boxTopBorder("a label that does not fit", 14, cardFrame())); !strings.Contains(top, "…") || ansi.StringWidth(top) != 14 {
		t.Errorf("label border %q", top)
	}
}
