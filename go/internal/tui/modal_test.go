package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// Every floating box is one of the three sizes, on a roomy and on a small terminal alike.
func TestModalBoxesHaveOneOfThreeWidths(t *testing.T) {
	for _, size := range []struct{ w, h int }{{100, 30}, {80, 24}} {
		m := sized(t, nil)
		next, _ := m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		m = next.(model)
		m.rootMenu = rootMenu{roots: []string{m.root}, input: textinput.New()}
		m, _ = m.openText("test", "Title", "body", func(m model, _ string) (model, tea.Cmd) { return m, nil })
		m.agents = agentPicker{agents: []herdrAgent{{Agent: "claude", Status: "idle", Title: "t", Cwd: "/tmp"}}}
		vm := m.openValueMenu("Show", []string{"a", "b"}, "a", "apply", nil)
		cases := []struct {
			name string
			box  string
			size modalSize
		}{
			{"confirm", m.openConfirm(quitDialog).confirmBox(), modalSmall},
			{"value menu", vm.valueMenuBox(), modalSmall},
			{"palette", m.openPalette().paletteBox(), modalMedium},
			{"help", m.openHelp().helpBox(), modalMedium},
			{"root menu", m.rootMenuBox(), modalMedium},
			{"text box", m.textBox(), modalLarge},
			{"agents", m.agentsBox(), modalLarge},
		}
		for _, c := range cases {
			if got, want := lipgloss.Width(c.box), m.modalWidth(c.size)+2; got != want {
				t.Errorf("%dx%d %s box is %d wide, want %d", size.w, size.h, c.name, got, want)
			}
			if got := lipgloss.Width(c.box); got > size.w {
				t.Errorf("%dx%d %s box is wider than the terminal: %d", size.w, size.h, c.name, got)
			}
		}
	}
}

// The root menu shows a window of its rows around the cursor, so that the box fits the terminal.
func TestRootMenuWindowsItsRows(t *testing.T) {
	m := sized(t, nil)
	var roots []string
	for i := range 60 {
		roots = append(roots, fmt.Sprintf("/srv/catalogue-%02d", i))
	}
	m.rootMenu = rootMenu{roots: roots, cursor: 30, input: textinput.New()}
	box := ansi.Strip(m.rootMenuBox())
	if h := strings.Count(box, "\n") + 1; h > m.height {
		t.Errorf("root menu is %d rows high on %d", h, m.height)
	}
	if !strings.Contains(box, "catalogue-30") || strings.Contains(box, "catalogue-00") || strings.Contains(box, "catalogue-59") {
		t.Errorf("the window does not show the cursor row alone with its neighbours:\n%s", box)
	}
}

// A long list of findings in the field confirmation scrolls with the arrow and page keys; n
// discards without a write.
func TestFieldConfirmScrollsItsFindings(t *testing.T) {
	m := sized(t, nil)
	var findings []glossary.ImpactFinding
	for i := range 40 {
		findings = append(findings, glossary.ImpactFinding{Message: fmt.Sprintf("finding %02d", i), Kind: glossary.FindingDependent})
	}
	m.overlay = overlayFieldConfirm
	m.pending = &fieldPlan{edit: fieldEdit{name: "Alpha", field: "status"}, plans: []*glossary.Plan{{Findings: findings}}}
	box := ansi.Strip(m.fieldConfirmBox())
	rows := m.bodyRows(len(m.fieldConfirmLines()))
	if !strings.Contains(box, "finding 00") || strings.Contains(box, fmt.Sprintf("finding %02d", rows)) {
		t.Fatalf("the box does not start at the first finding:\n%s", box)
	}
	m, _ = press(m, "j")
	if !strings.Contains(ansi.Strip(m.fieldConfirmBox()), fmt.Sprintf("rows 2-%d of 40", rows+1)) {
		t.Errorf("one row down: %s", ansi.Strip(m.fieldConfirmBox()))
	}
	m, _ = press(m, "pgdn")
	if m.fieldScroll != rows+1 {
		t.Errorf("a page down scrolls to %d, got %d", rows+1, m.fieldScroll)
	}
	m, _ = press(m, "pgdn", "pgdn", "pgdn", "pgdn", "pgdn")
	if got := ansi.Strip(m.fieldConfirmBox()); !strings.Contains(got, "finding 39") || !strings.Contains(got, "of 40") {
		t.Errorf("the end does not show the last finding:\n%s", got)
	}
	m, _ = press(m, "pgup", "pgup", "pgup", "pgup", "pgup", "pgup", "pgup", "pgup", "pgup")
	if m.fieldScroll != 0 {
		t.Errorf("scroll = %d after paging back up, want 0", m.fieldScroll)
	}
	m, _ = press(m, "n")
	if m.overlay != overlayNone || m.pending != nil || m.fieldScroll != 0 {
		t.Errorf("n: overlay %v, pending %v, scroll %d; want a closed box", m.overlay, m.pending != nil, m.fieldScroll)
	}
}

// A footer wider than the box wraps between hints, in colour too: no line ends inside a hint.
func TestModalFooterWrapsBetweenHints(t *testing.T) {
	hints := []string{"a first", "b second hint", "c third", "d fourth hint", "e fifth", "f sixth hint"}
	var bs []keybind.Binding
	for _, h := range hints {
		k, desc, _ := strings.Cut(h, " ")
		bs = append(bs, keybind.NewBinding(keybind.WithKeys(k), keybind.WithHelp(k, desc)))
	}
	box := ansi.Strip(modalPanel("T", "body", renderBindings(bs), 30, theme.BorderFocus))
	lines := strings.Split(box, "\n")
	foot := lines[3 : len(lines)-1] // top border, title, body, then the footer rows
	if len(foot) < 2 {
		t.Fatalf("footer did not wrap:\n%s", box)
	}
	for _, l := range foot {
		l = strings.ReplaceAll(strings.Trim(l, "│ "), nbsp, " ")
		l = strings.TrimSuffix(l, " ·")
		for _, piece := range strings.Split(l, " · ") {
			if !slices.Contains(hints, piece) {
				t.Errorf("footer line %q holds %q, which is no whole hint:\n%s", l, piece, box)
			}
		}
	}
}
