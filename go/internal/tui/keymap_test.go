package tui

import (
	"reflect"
	"testing"

	keybind "github.com/charmbracelet/bubbles/key"
)

// ctrl+s and ctrl+q are the terminal's flow control (KEY-19): no binding may take them.
func TestKeymapNoCtrlSQ(t *testing.T) {
	v := reflect.ValueOf(keys)
	for i := range v.NumField() {
		b := v.Field(i).Interface().(keybind.Binding)
		for _, k := range b.Keys() {
			if k == "ctrl+s" || k == "ctrl+q" {
				t.Errorf("binding %s takes %s", v.Type().Field(i).Name, k)
			}
		}
	}
}

// Every binding of the map is listed by the help in exactly one group.
func TestEveryBindingInOneHelpGroup(t *testing.T) {
	id := func(b keybind.Binding) string { return b.Help().Key + "|" + b.Help().Desc }
	count := map[string]int{}
	for _, g := range keys.helpGroups() {
		for _, b := range g.bindings {
			count[id(b)]++
		}
	}
	v := reflect.ValueOf(keys)
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		b := v.Field(i).Interface().(keybind.Binding)
		if n := count[id(b)]; n != 1 {
			t.Errorf("binding %s is in %d help groups, want 1", name, n)
		}
	}
}

// In the text box enter saves, ctrl+j and alt+enter start a new line.
func TestTextBoxEnterSavesNewlineKeysInsertLine(t *testing.T) {
	m := searchedOnFixture(t, "unused")
	m, _ = press(m, "n", "a", "alt+enter", "b", "ctrl+j", "c")
	if m.overlay != overlayText || m.text.area.Value() != "a\nb\nc" {
		t.Fatalf("overlay %v, text %q; want the open box holding three lines", m.overlay, m.text.area.Value())
	}
	if m, _ = press(m, "enter"); m.overlay != overlayNone || len(m.buf.entries) != 1 || m.buf.entries[0].Note != "a\nb\nc" {
		t.Errorf("enter: overlay %v, buffer %+v; want the note saved", m.overlay, m.buf.entries)
	}
}
