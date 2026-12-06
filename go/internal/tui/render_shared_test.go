package tui

import (
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// The cursor marker of a list is always drawn: Accent with the focus, Dim without (VIS-12).
func TestRenderPaneCursorMarker(t *testing.T) {
	p := pane{rows: []string{"one", "two"}, cursor: 1, isList: true}
	focused, idle := theme.Accent.Render("▸ "), theme.Dim.Render("▸ ")
	if out := renderPane(p, "T", 20, 3, true); !strings.Contains(out, focused+"two") || strings.Contains(out, idle) {
		t.Errorf("focused pane lacks the accent marker before the cursor row:\n%q", out)
	}
	if out := renderPane(p, "T", 20, 3, false); !strings.Contains(out, idle+"two") || strings.Contains(out, focused) {
		t.Errorf("unfocused pane lacks the dim marker before the cursor row:\n%q", out)
	}
}
