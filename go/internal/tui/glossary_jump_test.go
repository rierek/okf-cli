package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
)

// Verification 7: O on a term of ext opens the project ext with the cursor on the term; esc restores
// the old root, filter and cursor.
func TestGlossaryJumpAndBack(t *testing.T) {
	root := glossaryFixture(t, ownRegister)
	m := glossaryOn(t, root)
	m.root = root
	m.gloss.f.allRegisters = true
	m = walkTo(t, m.rebuildGlossary(), "Outer", "Basics", "Shared")
	before := m.gloss.cursorKey()
	m, _ = press(m, "O")
	if want := filepath.Join(filepath.Dir(root), "ext"); m.root != want {
		t.Fatalf("root after O = %q, want %q", m.root, want)
	}
	if !strings.Contains(m.View(), "Glossary · ext") {
		t.Errorf("tree title does not name ext:\n%s", m.View())
	}
	if n := m.gloss.focused(); n == nil || n.label != "Shared" {
		t.Errorf("cursor after O on %v, want Shared", n)
	}
	if m.gloss.f.allRegisters {
		t.Error("the jump keeps the old filter, want the default")
	}
	m, _ = press(m, "esc")
	if m.root != root || !m.gloss.f.allRegisters || m.gloss.cursorKey() != before || len(m.gloss.back) != 0 {
		t.Errorf("after esc: root %q, allRegisters %v, cursor %q, back %d; want %q, true, %q, 0",
			m.root, m.gloss.f.allRegisters, m.gloss.cursorKey(), len(m.gloss.back), root, before)
	}
}

// Verification 7: a KC root has no jump; a register without a declaring project gives a toast.
func TestGlossaryJumpRefused(t *testing.T) {
	kc := glossaryFixture(t, "")
	write(t, kc+"/.okf.toml", "[published]\next = \"ext.jsonl\"\n")
	write(t, kc+"/ext.jsonl", extRegister)
	m := glossaryOn(t, kc)
	m = m.landOn("ext", "e001")
	if n := m.gloss.focused(); n == nil || n.label != "Shared" {
		t.Fatalf("KC root: cursor on %v, want Shared", n)
	}
	if offersJump(m) {
		t.Error("KC root: footer offers O")
	}
	if after, _ := press(m, "O"); after.root != m.root || after.toast != nil {
		t.Error("KC root: O changed the view")
	}

	root := glossaryFixture(t, ownRegister)
	if err := os.Remove(filepath.Join(filepath.Dir(root), "ext", ".okf.toml")); err != nil {
		t.Fatal(err)
	}
	m = walkTo(t, glossaryOn(t, root), "Outer", "Basics", "Shared")
	if !offersJump(m) {
		t.Error("foreign term: footer lacks O")
	}
	old := m.root
	m, _ = press(m, "O")
	if m.toast == nil || m.toast.title != "Project not found" || m.root != old {
		t.Errorf("no project: toast %+v, root %q", m.toast, m.root)
	}
}

// offersJump tells whether the footer offers O.
func offersJump(m model) bool {
	return slices.ContainsFunc(m.glossaryFooter(), func(b keybind.Binding) bool { return b.Help().Desc == keys.GlossaryJump.Help().Desc })
}

// Verification 9: the list footer of every row fits two lines at width 100, as the search footer does.
func TestGlossaryFooterTwoLines(t *testing.T) {
	m := draftOn(t)
	check := func(label string) {
		t.Helper()
		if h := lipgloss.Height(footer(renderBindings(m.glossaryFooter()), 98)); h > 2 {
			t.Errorf("%s: footer is %d lines at width 100, want at most 2: %s", label, h, renderBindings(m.glossaryFooter()))
		}
	}
	check("draft term")
	// Every row of the tree, nodes with children included.
	for i := range m.gloss.rows {
		m.gloss.cursor = i
		check(fmt.Sprintf("row %d", i))
	}
}

// Verification 10: the help of each view leaves out the groups of the other view, and in the glossary
// no key stands twice within one context. Bindings not named here act in the tree list.
func TestHelpPerView(t *testing.T) {
	groups := func(s screenKind) map[string]bool {
		out := map[string]bool{}
		for _, e := range helpEntries(s) {
			out[e.group] = true
		}
		return out
	}
	if g := groups(screenGlossary); g["Search"] || g["Buffer entries"] {
		t.Errorf("glossary help shows %v", g)
	}
	if g := groups(screenSearch); g["Glossary"] || g["Cards"] {
		t.Errorf("search help shows %v", g)
	}
	context := map[string]string{
		keys.Run.Help().Desc: "query", keys.Back.Help().Desc: "field",
		keys.Confirm.Help().Desc: "dialog", keys.Cancel.Help().Desc: "dialog",
		keys.TextSave.Help().Desc: "text", keys.TextNewline.Help().Desc: "text", keys.TextEdit.Help().Desc: "text",
		keys.ArrowUp.Help().Desc: "menu", keys.ArrowDown.Help().Desc: "menu", keys.ShowDetail.Help().Desc: "menu", keys.Pick.Help().Desc: "menu",
		keys.ToastDismiss.Help().Desc: "toast",
		keys.FieldPrev.Help().Desc:    "filter", keys.FieldNext.Help().Desc: "filter", keys.Open.Help().Desc: "filter", keys.Toggle.Help().Desc: "filter",
		keys.CardEdit.Help().Desc: "detail",
		keys.Palette.Help().Desc:  "any", keys.QuitNow.Help().Desc: "any", keys.Send.Help().Desc: "any",
	}
	seen := map[string]string{}
	for _, g := range keys.helpGroups() {
		if g.views != nil && !slices.Contains(g.views, screenGlossary) {
			continue
		}
		for _, b := range g.bindings {
			ctx := context[b.Help().Desc]
			if ctx == "" {
				ctx = "list"
			}
			for _, k := range b.Keys() {
				id := ctx + " " + k
				if other, ok := seen[id]; ok {
					t.Errorf("key %q in context %s: %q and %q", k, ctx, other, b.Help().Desc)
				}
				seen[id] = b.Help().Desc
			}
		}
	}
}
