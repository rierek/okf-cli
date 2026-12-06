// Adapted from lif internal/tui/box_confirm_quit.go and box_confirm_delete.go at commit 2056715:
// one confirm dialog for every action, with the red border of box_confirm_delete.go for
// destructive ones.

package tui

import (
	"fmt"

	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// confirmKind names the action a confirm dialog guards; keyConfirm runs it on confirm. A later
// task adds its kind here and its case to runConfirm.
type confirmKind int

const (
	confirmQuit confirmKind = iota
	confirmSemanticRefresh
	confirmClearBuffer
)

// confirmDialog describes one confirm dialog. A destructive one gets a red border and title.
type confirmDialog struct {
	kind        confirmKind
	title       string
	body        string
	yes         string // what enter/y does, e.g. "quit"
	destructive bool
}

// quitDialog is the dialog of `q`.
var quitDialog = confirmDialog{kind: confirmQuit, title: "Quit?", body: "Really quit okf?", yes: "quit"}

// clearBufferDialog is the red dialog of `C` in the buffer view.
func clearBufferDialog(n int) confirmDialog {
	return confirmDialog{
		kind: confirmClearBuffer, title: "Clear buffer?", yes: "clear", destructive: true,
		body: fmt.Sprintf("Remove all %d entries and their notes?\nThis cannot be undone.", n),
	}
}

// quit ends the program, unless a register write runs: the program would end in the middle of
// it. The toast asks to try again afterwards. It serves the quit key q, its confirm dialog and the
// quit after the handoff; ctrl+c (handleKey) bypasses it and quits at once.
func (m model) quit() (tea.Model, tea.Cmd) {
	if m.writing {
		return m.showToast(toastWarn, "Writing… quit after it finishes", "", false)
	}
	return m, tea.Quit
}

// askQuit is the quit key: the confirm dialog, or the toast of quit while a write runs.
func (m model) askQuit() (tea.Model, tea.Cmd) {
	if m.writing {
		return m.quit()
	}
	return m.openConfirm(quitDialog), nil
}

// openConfirm shows d, replacing any other overlay: there is one overlay at a time.
func (m model) openConfirm(d confirmDialog) model {
	m.overlay, m.confirm = overlayConfirm, d
	return m
}

// keyConfirm handles input while a confirm dialog is open (full capture).
func (m model) keyConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keybind.Matches(msg, keys.Confirm):
		kind := m.confirm.kind
		m.overlay = overlayNone
		return m.runConfirm(kind)
	case keybind.Matches(msg, keys.Cancel):
		kind := m.confirm.kind
		m.overlay = overlayNone
		if kind == confirmSemanticRefresh {
			return m.showToast(toastInfo, "Semantic refresh skipped", "", false)
		}
	}
	return m, nil
}

// runConfirm runs the action a confirmed dialog guards.
func (m model) runConfirm(kind confirmKind) (tea.Model, tea.Cmd) {
	switch kind {
	case confirmQuit:
		return m.quit()
	case confirmSemanticRefresh:
		return m.startSemantic()
	case confirmClearBuffer:
		m.buf, m.bufCursor = buffer{}, 0
		m = m.focusBuffer()
	}
	return m, nil
}

// confirmBox renders the confirm dialog in the small box; a destructive one has the red frame.
func (m model) confirmBox() string {
	d := m.confirm
	footer := renderBindings([]keybind.Binding{relabel(keys.Confirm, d.yes), relabel(keys.Cancel, "cancel")})
	body := "\n" + theme.Dim.Render(d.body) + "\n"
	if !d.destructive {
		return modalPanel(d.title, body, footer, m.modalWidth(modalSmall), theme.BorderFocus)
	}
	title := lipgloss.NewStyle().Foreground(theme.Danger).Bold(true).Render(d.title)
	return modalPanel(title, body, footer, m.modalWidth(modalSmall), theme.Danger)
}
