// The jump from a foreign entry of the glossary view into the project that owns it, and back.

package tui

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rierek/okf-cli/go/internal/glossary"
)

// glossBack is one step back of the jump stack: the selected roots and the view state before a
// jump.
type glossBack struct {
	roots []string
	key   string
	f     gFilter
	open  map[string]bool
}

// jumpTarget is the foreign register and the entry ID a jump from n opens: a foreign term, or the
// foreign collection a collection reference finally names. A KC root has none: its foreign
// registers are copies without a known source.
func (m model) jumpTarget(n *gnode) (reg *glossary.Register, id string, ok bool) {
	set := m.gloss.set
	if n == nil || set == nil || set.Published {
		return nil, "", false
	}
	switch n.kind {
	case nodeTerm:
		if n.reg != nil && n.reg != set.Own && n.rec != nil {
			return n.reg, n.rec.ID, true
		}
	case nodeColRef:
		target, reg, missing := set.CollectionOrigin(n.rec)
		if missing == "" && target != nil && reg != set.Own {
			return reg, target.ID, true
		}
	}
	return nil, "", false
}

// jumpToSource opens the project of the foreign entry under the cursor with the cursor on the
// entry; the view state before it goes on the back stack. The new root is not remembered.
func (m model) jumpToSource() (tea.Model, tea.Cmd) {
	reg, id, ok := m.jumpTarget(m.gloss.focused())
	if !ok {
		return m, nil
	}
	root, err := glossary.ProjectRoot(reg)
	if err != nil {
		return m.showToast(toastError, "Project not found", err.Error(), true)
	}
	set, err := glossary.OpenAll(root)
	if err != nil {
		return m.showToast(toastError, "Glossary not read", err.Error(), true)
	}
	from := m.gloss.set.Own.Scope
	m.gloss.back = append(m.gloss.back, glossBack{slices.Clone(m.roots), m.gloss.cursorKey(), m.gloss.f, m.gloss.open})
	m, cmd := m.enterRoots([]string{root})
	m.gloss.f = gFilter{}
	m.gloss.open = map[string]bool{"root": true}
	m = m.showGlossary(set).landOn(set.Own.Scope, id).fixDetailFocus()
	m, toast := m.showToast(toastInfo, "Opened project "+set.Own.Scope, keys.Back.Help().Key+": back to "+from, false)
	return m, tea.Batch(cmd, toast)
}

// jumpBack returns to the view before the last jump, or to the search screen when no jump stands.
// A root that cannot be read again keeps the stack and shows a toast.
func (m model) jumpBack() (tea.Model, tea.Cmd) {
	if len(m.gloss.back) == 0 {
		return m.showView(screenSearch)
	}
	b := m.gloss.back[len(m.gloss.back)-1]
	set, err := glossary.OpenAll(b.roots[0])
	if err != nil {
		return m.showToast(toastError, "Glossary not read", err.Error(), true)
	}
	m.gloss.back = m.gloss.back[:len(m.gloss.back)-1]
	m, cmd := m.enterRoots(b.roots)
	m.gloss.f, m.gloss.open = b.f, b.open
	m = m.showGlossary(set)
	if i := slices.IndexFunc(m.gloss.rows, func(r grow) bool { return r.n.key == b.key }); i >= 0 {
		m.gloss.cursor = i
	}
	m = m.fixDetailFocus()
	return m, cmd
}
