// Pattern from lif internal/tui/keymap.go at commit 2056715, adapted: the okf key map. Written, not
// copied: it holds the okf bindings only.

package tui

import (
	keybind "github.com/charmbracelet/bubbles/key"
)

// keyMap is the one source of every keybinding. The footer, the header hints and the help overlay
// are generated from it, and re-binding a key changes exactly one place. A later task adds its
// bindings here, to helpGroups and to paletteCommands, nowhere else.
type keyMap struct {
	Up         keybind.Binding // up, k: cursor up
	Down       keybind.Binding // down, j: cursor down
	ArrowUp    keybind.Binding // up: previous row of a menu with a search field, where letters type
	ArrowDown  keybind.Binding // down: next row of a menu with a search field
	Top        keybind.Binding // g, home: first hit
	Bottom     keybind.Binding // G, end: last hit
	PageUp     keybind.Binding // pgup: scroll a preview up by a page
	PageDown   keybind.Binding // pgdn: scroll a preview down by a page
	ShowDetail keybind.Binding // enter: take the row of a menu or the palette
	Pick       keybind.Binding // space: toggle the root under the cursor of the root menu

	// Focus ring: tab and shift+tab step the focus to the next and previous target.
	FocusIn  keybind.Binding
	FocusOut keybind.Binding

	Back         keybind.Binding // esc: leave the text field, close an overlay, step back out of a view
	ToastDismiss keybind.Binding // esc: footer hint of a sticky toast; handleKey matches Back
	LayoutNext   keybind.Binding // v: next layout of the body
	LayoutPrev   keybind.Binding // V: previous layout of the body

	ViewSearch   keybind.Binding // S: search view
	ViewGlossary keybind.Binding // L: glossary view
	ViewTags     keybind.Binding // T: tags view
	ViewTypes    keybind.Binding // Y: types view
	ViewBuffer   keybind.Binding // B: buffer view

	Search  keybind.Binding // /: focus the query field
	Run     keybind.Binding // enter inside the query field: run the search
	Palette keybind.Binding // ctrl+k: command center, from every view, also inside the query field; an open overlay keeps the key
	Help    keybind.Binding // ?: help overlay, outside text input
	Quit    keybind.Binding // q: quit, after a confirm dialog
	QuitNow keybind.Binding // ctrl+c: quit at once, from every state (handled first in handleKey)
	Refresh keybind.Binding // r: choose the index to refresh (outside text inputs)

	Copy         keybind.Binding // y: copy the export of the buffer to the clipboard
	Send         keybind.Binding // A: hand the buffer to an agent pane, else the clipboard
	Edit         keybind.Binding // e: open the focused hit in the editor
	Task         keybind.Binding // t: record a maintenance task on the focused hit in the tracker
	Note         keybind.Binding // n: write the note of the focused hit or buffer entry
	BufferToggle keybind.Binding // space: add the focused hit or glossary entry to the buffer, or remove it
	BufferDrop   keybind.Binding // x: remove the entry under the cursor from the buffer
	BufferClear  keybind.Binding // C: clear the buffer, after a confirm dialog

	Filter      keybind.Binding // f: focus the filter bar
	FieldPrev   keybind.Binding // left, h: previous filter field
	FieldNext   keybind.Binding // right, l: next filter field
	Open        keybind.Binding // enter: open the menu of the focused filter field, take a menu row
	Toggle      keybind.Binding // space: flip a menu value
	FilterClear keybind.Binding // X: clear every filter but the root
	MenuClear   keybind.Binding // ctrl+x: clear every filter inside a value menu
	FacetApply  keybind.Binding // enter: make the value under the cursor the filter of the search

	TextSave    keybind.Binding // enter: save the text box
	TextNewline keybind.Binding // alt+enter, ctrl+j: new line in the text box
	TextEdit    keybind.Binding // ctrl+e: edit the text of the text box in the editor
	Confirm     keybind.Binding // enter or y: confirm a dialog (the dialog captures the key first)
	Cancel      keybind.Binding // esc or n: cancel a dialog

	NodeToggle          keybind.Binding // enter: open or close the glossary node under the cursor
	NodeOpen            keybind.Binding // right, l: open the glossary node
	NodeClose           keybind.Binding // left, h: close the open glossary node
	CardEdit            keybind.Binding // enter: open the focused card field, as its card key does
	GlossaryStatus      keybind.Binding // s: set the status of the own term under the cursor
	GlossaryNeutral     keybind.Binding // n: set language-neutral of the own term under the cursor
	GlossarySummary     keybind.Binding // c: edit the summary of the own term under the cursor
	GlossaryDescription keybind.Binding // d: edit the description of the own term under the cursor
	GlossaryAliases     keybind.Binding // i: edit the aliases of the own term under the cursor
	GlossaryAvoid       keybind.Binding // x: edit the avoid entries of the own term under the cursor
	GlossaryParents     keybind.Binding // p: edit the parents of the own term under the cursor
	GlossaryCollections keybind.Binding // o: edit the collections of the own term under the cursor
	GlossaryReferences  keybind.Binding // u: edit the references of the own term under the cursor
	GlossaryRename      keybind.Binding // R: rename the term or collection under the cursor
	GlossaryRemove      keybind.Binding // D: remove the entry under the cursor
	GlossaryJump        keybind.Binding // O: open the foreign entry under the cursor in its own project
}

func newKeyMap() keyMap {
	bind := func(desc string, helpKey string, ks ...string) keybind.Binding {
		return keybind.NewBinding(keybind.WithKeys(ks...), keybind.WithHelp(helpKey, desc))
	}
	return keyMap{
		Up:         bind("up", "↑/k", "up", "k"),
		Down:       bind("down", "↓/j", "down", "j"),
		ArrowUp:    bind("previous row", "↑", "up"),
		ArrowDown:  bind("next row", "↓", "down"),
		Top:        bind("first", "g", "g", "home"),
		Bottom:     bind("last", "G", "G", "end"),
		PageUp:     bind("page up", "pgup", "pgup"),
		PageDown:   bind("page down", "pgdn", "pgdown"),
		ShowDetail: bind("open", "enter", "enter"),
		Pick:       bind("toggle row", "space", " "),

		FocusIn:  bind("next focus", "tab", "tab"),
		FocusOut: bind("previous focus", "shift+tab", "shift+tab"),

		Back:         bind("back", "esc", "esc"),
		ToastDismiss: bind("dismiss", "esc", "esc"),
		LayoutNext:   bind("next layout", "v", "v"),
		LayoutPrev:   bind("previous layout", "V", "V"),

		ViewSearch:   bind("search", "S", "S"),
		ViewGlossary: bind("glossary", "L", "L"),
		ViewTags:     bind("tags", "T", "T"),
		ViewTypes:    bind("types", "Y", "Y"),
		ViewBuffer:   bind("buffer", "B", "B"),

		Search:  bind("query field", "/", "/"),
		Run:     bind("search", "enter", "enter"),
		Palette: bind("commands", "ctrl+k", "ctrl+k"),
		Help:    bind("help", "?", "?"),
		Quit:    bind("quit", "q", "q"),
		QuitNow: bind("quit now", "ctrl+c", "ctrl+c"),
		Refresh: bind("refresh index", "r", "r"),

		Copy:         bind("copy buffer", "y", "y"),
		Send:         bind("send to agent", "A", "A"),
		Edit:         bind("edit hit", "e", "e"),
		Task:         bind("maintenance task", "t", "t"),
		Note:         bind("note", "n", "n"),
		BufferToggle: bind("buffer add/remove", "space", " "),
		BufferDrop:   bind("remove entry", "x", "x"),
		BufferClear:  bind("clear buffer", "C", "C"),

		Filter:      bind("filter bar", "f", "f"),
		FieldPrev:   bind("previous field", "←/h", "left", "h"),
		FieldNext:   bind("next field", "→/l", "right", "l"),
		Open:        bind("open menu", "enter", "enter"),
		Toggle:      bind("toggle value", "space", " "),
		FilterClear: bind("clear filters", "X", "X"),
		MenuClear:   bind("clear filters (menu)", "ctrl+x", "ctrl+x"),
		FacetApply:  bind("filter search", "enter", "enter"),

		TextSave:    bind("save", "enter", "enter"),
		TextNewline: bind("new line", "ctrl+j", "alt+enter", "ctrl+j"),
		TextEdit:    bind("editor", "ctrl+e", "ctrl+e"),
		Confirm:     bind("confirm", "enter/y", "enter", "y"),
		Cancel:      bind("cancel", "esc/n", "esc", "n"),

		NodeToggle:          bind("open or close node", "enter", "enter"),
		NodeOpen:            bind("open node", "→/l", "right", "l"),
		NodeClose:           bind("close node", "←/h", "left", "h"),
		CardEdit:            bind("edit field", "enter", "enter"),
		GlossaryStatus:      bind("status (draft term)", "s", "s"),
		GlossaryNeutral:     bind("language neutral", "n", "n"),
		GlossarySummary:     bind("summary", "c", "c"),
		GlossaryDescription: bind("description", "d", "d"),
		GlossaryAliases:     bind("aliases", "i", "i"),
		GlossaryAvoid:       bind("avoid", "x", "x"),
		GlossaryParents:     bind("parents", "p", "p"),
		GlossaryCollections: bind("collections (direct)", "o", "o"),
		GlossaryReferences:  bind("references", "u", "u"),
		GlossaryRename:      bind("rename entry", "R", "R"),
		GlossaryRemove:      bind("remove register entry", "D", "D"),
		GlossaryJump:        bind("open in its project", "O", "O"),
	}
}

var keys = newKeyMap()

// relabel is b with another description: the hint of an overlay footer says what the key does
// there.
func relabel(b keybind.Binding, desc string) keybind.Binding {
	return keybind.NewBinding(keybind.WithKeys(b.Keys()...), keybind.WithHelp(b.Help().Key, desc))
}

// helpGroup is one titled block of the help overlay; views names the screens it shows in, nil all.
type helpGroup struct {
	title    string
	views    []screenKind
	bindings []keybind.Binding
}

// helpGroups is the structure of the help overlay: every binding of the map appears in exactly
// one group (TestEveryBindingInOneHelpGroup). Send and Copy act in every view (handleKey), so
// they stand in Global.
func (k keyMap) helpGroups() []helpGroup {
	search, gloss := []screenKind{screenSearch}, []screenKind{screenGlossary}
	return []helpGroup{
		{"Navigation", nil, []keybind.Binding{k.Up, k.Down, k.Top, k.Bottom, k.PageUp, k.PageDown, k.FocusIn, k.FocusOut, k.Search, k.Run, k.Back, k.LayoutNext, k.LayoutPrev}},
		{"Views", nil, []keybind.Binding{k.ViewSearch, k.ViewGlossary, k.ViewTags, k.ViewTypes, k.ViewBuffer}},
		{"Search", search, []keybind.Binding{k.Edit, k.Task}},
		{"Buffer", []screenKind{screenSearch, screenGlossary}, []keybind.Binding{k.BufferToggle}},
		{"Buffer entries", []screenKind{screenSearch, screenBuffer}, []keybind.Binding{k.Note, k.BufferDrop, k.BufferClear}},
		{"Text", nil, []keybind.Binding{k.TextSave, k.TextNewline, k.TextEdit}},
		{"Dialogs", nil, []keybind.Binding{k.Confirm, k.Cancel}},
		{"Menus", nil, []keybind.Binding{k.ArrowUp, k.ArrowDown, k.ShowDetail, k.Pick}},
		{"Global", nil, []keybind.Binding{k.Palette, k.Help, k.Quit, k.QuitNow, k.Send, k.Copy, k.ToastDismiss}},
		{"Index", nil, []keybind.Binding{k.Refresh}},
		{"Filters", nil, []keybind.Binding{k.Filter, k.FieldPrev, k.FieldNext, k.Open, k.Toggle, k.FilterClear, k.MenuClear}},
		{"Facets", []screenKind{screenTags, screenTypes}, []keybind.Binding{k.FacetApply}},
		{"Glossary", gloss, []keybind.Binding{k.NodeToggle, k.NodeOpen, k.NodeClose, k.GlossaryRename, k.GlossaryRemove, k.GlossaryJump}},
		{"Cards", gloss, []keybind.Binding{k.CardEdit, k.GlossaryStatus, k.GlossaryNeutral, k.GlossarySummary, k.GlossaryDescription,
			k.GlossaryAliases, k.GlossaryAvoid, k.GlossaryParents, k.GlossaryCollections, k.GlossaryReferences}},
	}
}

// globalBindings are the hints at the right of the header. Inside a text field the letter keys
// type, so the hints name the keys that work there.
func globalBindings(inInput bool) []keybind.Binding {
	if inInput {
		return []keybind.Binding{keys.Palette, keys.QuitNow}
	}
	return []keybind.Binding{keys.Palette, keys.Help, keys.Quit}
}
