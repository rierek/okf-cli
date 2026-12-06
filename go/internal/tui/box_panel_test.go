// Ported from lif internal/tui/box_panel_test.go (TestPanelBoxMultilineContent,
// TestPanelBoxEmptyContent), without the hotkey cases: the cards have no keys yet.

package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Multi-line content is framed one content line per │ … │ row, every line is exactly the box width,
// and the label stands in the top border.
func TestPanelBoxMultilineContent(t *testing.T) {
	const w = 30
	lines := strings.Split(panelBox("Body", "first line\nsecond line\nthird", w), "\n")
	if len(lines) != 5 { // top + 3 content + bottom
		t.Fatalf("want 5 lines (top+3 content+bottom), got %d: %q", len(lines), lines)
	}
	for i, ln := range lines {
		if got := lipgloss.Width(ln); got != w {
			t.Errorf("line %d width = %d, want %d: %q", i, got, w, ln)
		}
	}
	if top := ansi.Strip(lines[0]); !strings.HasPrefix(top, "╭─ Body ") {
		t.Errorf("top border missing label: %q", top)
	}
	for i, want := range []string{"first line", "second line", "third"} {
		if got := ansi.Strip(lines[i+1]); !strings.Contains(got, want) {
			t.Errorf("content line %d missing %q: %q", i, want, got)
		}
	}
	if bot := ansi.Strip(lines[4]); !strings.HasPrefix(bot, "╰") {
		t.Errorf("bottom border malformed: %q", bot)
	}
}

// Empty content still renders exactly one blank framed line, never a panel without height.
func TestPanelBoxEmptyContent(t *testing.T) {
	const w = 20
	lines := strings.Split(panelBox("Relations", "", w), "\n")
	if len(lines) != 3 {
		t.Fatalf("want 3 lines (top+1 blank+bottom), got %d: %q", len(lines), lines)
	}
	for i, ln := range lines {
		if got := lipgloss.Width(ln); got != w {
			t.Errorf("line %d width = %d, want %d: %q", i, got, w, ln)
		}
	}
	if mid := ansi.Strip(lines[1]); !strings.HasPrefix(mid, "│") || !strings.HasSuffix(mid, "│") {
		t.Errorf("blank content line not framed: %q", mid)
	}
}

// A content line longer than the inner width is cut, the frame keeps its width.
func TestPanelBoxCutsLongLines(t *testing.T) {
	const w = 12
	for i, ln := range strings.Split(panelBox("Summary", strings.Repeat("x", 40), w), "\n") {
		if got := lipgloss.Width(ln); got != w {
			t.Errorf("line %d width = %d, want %d: %q", i, got, w, ln)
		}
	}
}
