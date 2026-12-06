// The root menu and the root switch. The menu lists the selected roots, the configured root and
// the roots used in earlier sessions (the TUI state file), plus a field for a typed path. One or
// more roots are selected; a root that is no catalogue is refused with a toast and stays off.

package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/tui/theme"
)

// rootMenu is the state of overlayRoot: the roots on offer, the ones selected, the cursor over
// them and the path field below them (cursor == len(roots)).
type rootMenu struct {
	roots    []string
	selected []string // the roots that are on, in selection order
	cursor   int      // over the roots the query leaves, then the path field
	search   menuSearch
	input    textinput.Model
}

// rootsKey identifies a selection of roots in the answers of work started for it.
func rootsKey(roots []string) string { return strings.Join(roots, "\n") }

// rootOf is the root of roots that holds abs, the longest one if they nest; roots[0] when none
// holds it.
func rootOf(abs string, roots []string) string {
	best := roots[0]
	found := false
	for _, r := range roots {
		if strings.HasPrefix(abs, r+string(filepath.Separator)) && (!found || len(r) > len(best)) {
			best, found = r, true
		}
	}
	return best
}

// sameRoots reports whether a and b select the same roots in the same order.
func sameRoots(a, b []string) bool {
	return slices.EqualFunc(a, b, func(x, y string) bool { return fileID(x) == fileID(y) })
}

// indexOfRoot is the index of root in roots by identity, -1 if absent.
func indexOfRoot(roots []string, root string) int {
	id := fileID(root)
	return slices.IndexFunc(roots, func(r string) bool { return fileID(r) == id })
}

// validateRoot resolves a typed or chosen path as the CLI resolves --root (`~` expanded, made
// absolute) and refuses a path that is no directory or holds no catalogue.
func validateRoot(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", errors.New("enter a path")
	}
	root, err := catalogue.CatalogueRoot(input, false)
	if err != nil {
		return "", err
	}
	if !catalogue.RealFS.IsDir(root) {
		return "", fmt.Errorf("root not found: %s", root)
	}
	if !catalogue.HasMarker(root) {
		return "", fmt.Errorf("no catalogue in %s (it needs .okf.toml, or SPEC.md and TYPES.md)", root)
	}
	return root, nil
}

// rootRememberedMsg is the end of remembering the start root; err is a failed write of the state
// file.
type rootRememberedMsg struct{ err error }

// rememberRootCmd remembers root for later sessions, off the UI loop; the answer is
// rootRememberedMsg. A root that fails validateRoot (no directory, no catalogue marker) is not
// remembered and gives no answer, so the menu never offers a root the user could not switch to.
func rememberRootCmd(root string) tea.Cmd {
	return func() tea.Msg {
		valid, err := validateRoot(root)
		if err != nil {
			return nil
		}
		return rootRememberedMsg{err: rememberRoot(valid)}
	}
}

// handleRootRemembered shows a state file that cannot be written as a sticky toast, unless the
// toast slot already holds a message (an invalid [tui] section).
func (m model) handleRootRemembered(msg rootRememberedMsg) (tea.Model, tea.Cmd) {
	if msg.err == nil || m.toast != nil {
		return m, nil
	}
	return m.showToast(toastWarn, "Could not remember the root", msg.err.Error(), true)
}

// openRootMenu opens the root menu with the selected roots on top and the cursor on the first. A
// configured root or a state file that cannot be read shows as a toast; the menu lists what could
// be read.
func (m model) openRootMenu() (model, tea.Cmd) {
	roots := slices.Clone(m.roots)
	var problems []string
	configured, err := catalogue.ConfiguredRoot()
	if err != nil {
		problems = append(problems, err.Error())
	}
	state, err := loadState()
	if err != nil {
		problems = append(problems, err.Error())
	}
	for _, r := range append([]string{configured}, state.Roots...) {
		if r != "" && indexOfRoot(roots, r) < 0 {
			roots = append(roots, r)
		}
	}
	in := textinput.New()
	in.Prompt = "path: "
	in.PromptStyle = theme.Accent
	in.Placeholder = "another catalogue"
	in.PlaceholderStyle = theme.Placeholder
	m.rootMenu = rootMenu{roots: roots, selected: slices.Clone(m.roots), input: in}
	m.overlay = overlayRoot
	if len(problems) > 0 {
		return m.showToast(toastError, "Reading the known roots failed", strings.Join(problems, "\n"), false)
	}
	return m, nil
}

// keyRoot handles input while the root menu is open (full capture): up and down (tab, shift+tab)
// walk the roots and the path field, enter or space toggles the root under the cursor, enter in
// the path field adds the typed path to the roots and selects it, printable keys on a root row
// type a query that narrows the roots, esc clears a query or else closes and switches to the
// selection when it changed. In the path field every other key types, space and / too.
func (m model) keyRoot(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	rm := m.rootMenu
	roots := rm.visible()
	inField := rm.cursor == len(roots)
	move := func(to int) {
		rm.cursor = min(max(to, 0), len(roots))
		if rm.cursor == len(roots) {
			rm.input.Focus()
		} else {
			rm.input.Blur()
		}
	}
	// A root row types every printable key into the query; the path field types them itself. A
	// query that left no root stays editable from the field, and esc clears it from anywhere.
	if !inField || len(roots) == 0 || (keybind.Matches(msg, keys.Back) && rm.search.query != "") {
		if search, before, handled := rm.search.edit(msg); handled {
			rm.search = search
			if search.query != before {
				roots = rm.visible()
				move(0)
			}
			m.rootMenu = rm
			return m, nil
		}
	}
	switch {
	case keybind.Matches(msg, keys.Back):
		m.overlay = overlayNone
		if sameRoots(rm.selected, m.roots) {
			return m, nil
		}
		return m.switchRoots(rm.selected)
	case keybind.Matches(msg, keys.ArrowUp), keybind.Matches(msg, keys.FocusOut):
		move(rm.cursor - 1)
	case keybind.Matches(msg, keys.ArrowDown), keybind.Matches(msg, keys.FocusIn):
		move(rm.cursor + 1)
	case inField && keybind.Matches(msg, keys.Open):
		root, err := validateRoot(rm.input.Value())
		if err != nil {
			return m.showToast(toastError, "Root not added", err.Error(), false)
		}
		if indexOfRoot(rm.roots, root) < 0 {
			rm.roots = append(slices.Clone(rm.roots), root)
		}
		if indexOfRoot(rm.selected, root) < 0 {
			rm.selected = append(slices.Clone(rm.selected), root)
		}
		rm.input.SetValue("")
		rm.cursor = len(rm.visible())
	case keybind.Matches(msg, keys.Open), !inField && keybind.Matches(msg, keys.Pick):
		return m.toggleRoot(rm, roots[rm.cursor])
	case inField:
		var cmd tea.Cmd
		rm.input, cmd = rm.input.Update(msg)
		m.rootMenu = rm
		return m, cmd
	}
	m.rootMenu = rm
	return m, nil
}

// toggleRoot turns root off or on in the menu rm. The only selected root stays on; a root turned
// on must pass validateRoot and is appended to the selection. A refusal is a toast.
func (m model) toggleRoot(rm rootMenu, root string) (tea.Model, tea.Cmd) {
	m.rootMenu = rm
	if i := indexOfRoot(rm.selected, root); i >= 0 {
		if len(rm.selected) == 1 {
			return m.showToast(toastWarn, "One root stays selected", "", false)
		}
		m.rootMenu.selected = slices.Delete(slices.Clone(rm.selected), i, i+1)
		return m, nil
	}
	valid, err := validateRoot(root)
	if err != nil {
		return m.showToast(toastError, "Root not added", err.Error(), false)
	}
	m.rootMenu.selected = append(slices.Clone(rm.selected), valid)
	return m, nil
}

// visible is the roots the query leaves, in menu order.
func (rm rootMenu) visible() []string {
	if rm.search.query == "" {
		return rm.roots
	}
	return slices.DeleteFunc(slices.Clone(rm.roots), func(r string) bool { return !fuzzyMatch(rm.search.query, r) })
}

// switchRoots makes roots the selected roots (enterRoots) and remembers each for later sessions,
// off the UI loop; a state file that cannot be written shows as a toast (handleRootRemembered).
func (m model) switchRoots(roots []string) (tea.Model, tea.Cmd) {
	m, cmd := m.enterRoots(roots)
	cmds := []tea.Cmd{cmd}
	for _, r := range roots {
		cmds = append(cmds, rememberRootCmd(r))
	}
	return m, tea.Batch(cmds...)
}

// enterRoots makes roots the selected roots, roots[0] the primary root: the index dots are
// rechecked, and the query, the filters, the glossary filter, the list of the old roots and the
// toast are dropped (SRC-27). The concepts of the new roots are read into the snapshot, which
// lists them.
func (m model) enterRoots(roots []string) (model, tea.Cmd) {
	m, check := m.setRoots(roots)
	m = m.resetSearch()
	m.snap = snapshot{}
	m, load := m.reloadSnapshot()
	m.filters.selected = [filterFieldCount][]string{}
	m.filters.loaded = false
	m.gloss.input.SetValue("")
	m.gloss.f = gFilter{}
	m.toast = nil
	m.tags, m.types = newCatalogueView(), newCatalogueView()
	if m.isFacet() { // the open view lists the values of the new roots
		var view tea.Cmd
		m, view = m.showView(m.screen)
		return m, tea.Batch(check, load, view)
	}
	return m, tea.Batch(check, load)
}

// rootMenuBox renders the root menu: a box per root, [x] when selected; a long path shows its
// tail. The query line stands above the roots.
func (m model) rootMenuBox() string {
	rm := m.rootMenu
	w := m.modalWidth(modalMedium)
	roots := rm.visible()
	rows := make([]string, 0, len(roots)+1)
	for i, r := range roots {
		box := theme.Dim.Render("[ ]")
		if indexOfRoot(rm.selected, r) >= 0 {
			box = theme.Accent.Render("[x]")
		}
		cursor, label := "  ", tail(tildePath(r), w-4-4) // padding, the cursor column, the box and a space
		if i == rm.cursor {
			cursor, label = theme.Accent.Render("▸ "), theme.Header.Render(label)
		}
		rows = append(rows, cursor+box+" "+label)
	}
	cursor := "  "
	if rm.cursor == len(roots) {
		cursor = theme.Accent.Render("▸ ")
	}
	rm.input.Width = max(w-2-len(rm.input.Prompt)-4, 8)
	rows = append(rows, cursor+rm.input.View())
	footer := renderBindings([]keybind.Binding{menuToggle, relabel(keys.Back, "clear/close")})
	_, h := m.size()
	rows = windowAround(rows, max(3, h-10), rm.cursor) // FRM-14: the box fits the terminal, with the footer and the query line
	body := rm.search.line() + "\n" + strings.Join(rows, "\n")
	return modalPanel("Root", body, footer, w, theme.BorderFocus)
}
