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
	Up     keybind.Binding
	Down   keybind.Binding
	Top    keybind.Binding // g: first hit
	Bottom keybind.Binding // G: last hit

	DetailUp   keybind.Binding // ctrl+u: scroll the detail pane up
	DetailDown keybind.Binding // ctrl+d: scroll the detail pane down
	Layout     keybind.Binding // v, V: next and previous layout of the body
	Edit       keybind.Binding // e: open the focused hit in the editor

	BufferToggle keybind.Binding // space: add the focused hit to the buffer, or remove it
	Note         keybind.Binding // n: write the note of the focused hit or buffer entry
	Buffer       keybind.Binding // b: open the buffer view
	BufferBack   keybind.Binding // b, esc: leave the buffer view
	BufferDrop   keybind.Binding // x: remove the entry under the cursor from the buffer
	BufferClear  keybind.Binding // c: clear the buffer, after a confirm dialog
	TextSave     keybind.Binding // ctrl+s: save the text box
	TextEdit     keybind.Binding // ctrl+e: edit the text of the text box in the editor
	Send         keybind.Binding // ctrl+s: hand the buffer to an agent pane, else the clipboard
	Copy         keybind.Binding // y: copy the export of the buffer to the clipboard
	Task         keybind.Binding // t: record a maintenance task on the focused hit in the tracker

	// Focus ring: tab and shift+tab step the focus to the next and previous target.
	FocusIn  keybind.Binding
	FocusOut keybind.Binding

	Back    keybind.Binding // esc: leave the text field, dismiss a sticky toast, close an overlay
	Confirm keybind.Binding // enter or y: confirm a dialog (the dialog captures the key first)
	Cancel  keybind.Binding // esc or n: cancel a dialog
	Quit    keybind.Binding // q: quit, after a confirm dialog
	QuitNow keybind.Binding // ctrl+c: quit at once, from every state (handled first in handleKey)
	Help    keybind.Binding // ?: help overlay, outside text input
	Palette keybind.Binding // ctrl+k: command center, from every view, also inside the query field; an open overlay keeps the key
	Search  keybind.Binding // /: focus the query field
	Refresh keybind.Binding // r: choose an index to refresh (outside text inputs)
	Run     keybind.Binding // enter inside the query field: run the search

	Filter      keybind.Binding // f: focus the filter bar
	FieldPrev   keybind.Binding // left, h: previous filter field
	FieldNext   keybind.Binding // right, l: next filter field
	Open        keybind.Binding // enter: open the menu of the focused filter field, take a menu row
	Toggle      keybind.Binding // space, x: flip a menu value
	FilterClear keybind.Binding // X: clear every filter but the root

	NodeToggle          keybind.Binding // enter, space: open or close the glossary node under the cursor
	NodeOpen            keybind.Binding // right, l: open the glossary node
	NodeClose           keybind.Binding // left, h: close the glossary node, or go to its parent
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
	GlossaryMarker      keybind.Binding // m: put the marker pair of the collection under the cursor into the buffer
}

func newKeyMap() keyMap {
	return keyMap{
		Up:     keybind.NewBinding(keybind.WithKeys("up", "k"), keybind.WithHelp("↑/k", "up")),
		Down:   keybind.NewBinding(keybind.WithKeys("down", "j"), keybind.WithHelp("↓/j", "down")),
		Top:    keybind.NewBinding(keybind.WithKeys("g", "home"), keybind.WithHelp("g", "first hit")),
		Bottom: keybind.NewBinding(keybind.WithKeys("G", "end"), keybind.WithHelp("G", "last hit")),

		DetailUp:   keybind.NewBinding(keybind.WithKeys("ctrl+u"), keybind.WithHelp("ctrl+u", "detail up")),
		DetailDown: keybind.NewBinding(keybind.WithKeys("ctrl+d"), keybind.WithHelp("ctrl+d", "detail down")),
		Layout:     keybind.NewBinding(keybind.WithKeys("v", "V"), keybind.WithHelp("v/V", "layout")),
		Edit:       keybind.NewBinding(keybind.WithKeys("e"), keybind.WithHelp("e", "edit hit")),

		BufferToggle: keybind.NewBinding(keybind.WithKeys(" "), keybind.WithHelp("space", "add/remove hit")),
		Note:         keybind.NewBinding(keybind.WithKeys("n"), keybind.WithHelp("n", "note")),
		Buffer:       keybind.NewBinding(keybind.WithKeys("b"), keybind.WithHelp("b", "buffer")),
		BufferBack:   keybind.NewBinding(keybind.WithKeys("b", "esc"), keybind.WithHelp("b/esc", "back to search")),
		BufferDrop:   keybind.NewBinding(keybind.WithKeys("x"), keybind.WithHelp("x", "remove entry")),
		BufferClear:  keybind.NewBinding(keybind.WithKeys("c"), keybind.WithHelp("c", "clear buffer")),
		TextSave:     keybind.NewBinding(keybind.WithKeys("ctrl+s"), keybind.WithHelp("ctrl+s", "save text")),
		TextEdit:     keybind.NewBinding(keybind.WithKeys("ctrl+e"), keybind.WithHelp("ctrl+e", "edit text in editor")),
		Send:         keybind.NewBinding(keybind.WithKeys("ctrl+s"), keybind.WithHelp("ctrl+s", "send to agent")),
		Copy:         keybind.NewBinding(keybind.WithKeys("y"), keybind.WithHelp("y", "copy")),
		Task:         keybind.NewBinding(keybind.WithKeys("t"), keybind.WithHelp("t", "maintenance task")),

		FocusIn:  keybind.NewBinding(keybind.WithKeys("tab"), keybind.WithHelp("tab", "next focus")),
		FocusOut: keybind.NewBinding(keybind.WithKeys("shift+tab"), keybind.WithHelp("shift+tab", "previous focus")),

		Back:    keybind.NewBinding(keybind.WithKeys("esc"), keybind.WithHelp("esc", "back")),
		Confirm: keybind.NewBinding(keybind.WithKeys("enter", "y"), keybind.WithHelp("enter/y", "confirm")),
		Cancel:  keybind.NewBinding(keybind.WithKeys("esc", "n"), keybind.WithHelp("esc/n", "cancel")),
		Quit:    keybind.NewBinding(keybind.WithKeys("q"), keybind.WithHelp("q", "quit")),
		QuitNow: keybind.NewBinding(keybind.WithKeys("ctrl+c"), keybind.WithHelp("ctrl+c", "quit now")),
		Help:    keybind.NewBinding(keybind.WithKeys("?"), keybind.WithHelp("?", "help")),
		Palette: keybind.NewBinding(keybind.WithKeys("ctrl+k"), keybind.WithHelp("ctrl+k", "commands")),
		Search:  keybind.NewBinding(keybind.WithKeys("/"), keybind.WithHelp("/", "query field")),
		Refresh: keybind.NewBinding(keybind.WithKeys("r"), keybind.WithHelp("r", "refresh index")),
		Run:     keybind.NewBinding(keybind.WithKeys("enter"), keybind.WithHelp("enter", "search")),

		Filter:      keybind.NewBinding(keybind.WithKeys("f"), keybind.WithHelp("f", "filter bar")),
		FieldPrev:   keybind.NewBinding(keybind.WithKeys("left", "h"), keybind.WithHelp("←/h", "previous field")),
		FieldNext:   keybind.NewBinding(keybind.WithKeys("right", "l"), keybind.WithHelp("→/l", "next field")),
		Open:        keybind.NewBinding(keybind.WithKeys("enter"), keybind.WithHelp("enter", "open menu")),
		Toggle:      keybind.NewBinding(keybind.WithKeys(" ", "x"), keybind.WithHelp("space/x", "toggle value")),
		FilterClear: keybind.NewBinding(keybind.WithKeys("X"), keybind.WithHelp("X", "clear filters")),

		NodeToggle:          keybind.NewBinding(keybind.WithKeys("enter", " "), keybind.WithHelp("enter/space", "open or close node")),
		NodeOpen:            keybind.NewBinding(keybind.WithKeys("right", "l"), keybind.WithHelp("→/l", "open node")),
		NodeClose:           keybind.NewBinding(keybind.WithKeys("left", "h"), keybind.WithHelp("←/h", "close node")),
		CardEdit:            keybind.NewBinding(keybind.WithKeys("enter"), keybind.WithHelp("enter", "edit field")),
		GlossaryStatus:      keybind.NewBinding(keybind.WithKeys("s"), keybind.WithHelp("s", "status (draft term)")),
		GlossaryNeutral:     keybind.NewBinding(keybind.WithKeys("n"), keybind.WithHelp("n", "language neutral")),
		GlossarySummary:     keybind.NewBinding(keybind.WithKeys("c"), keybind.WithHelp("c", "summary")),
		GlossaryDescription: keybind.NewBinding(keybind.WithKeys("d"), keybind.WithHelp("d", "description")),
		GlossaryAliases:     keybind.NewBinding(keybind.WithKeys("i"), keybind.WithHelp("i", "aliases")),
		GlossaryAvoid:       keybind.NewBinding(keybind.WithKeys("x"), keybind.WithHelp("x", "avoid")),
		GlossaryParents:     keybind.NewBinding(keybind.WithKeys("p"), keybind.WithHelp("p", "parents")),
		GlossaryCollections: keybind.NewBinding(keybind.WithKeys("o"), keybind.WithHelp("o", "collections (direct)")),
		GlossaryReferences:  keybind.NewBinding(keybind.WithKeys("u"), keybind.WithHelp("u", "references")),
		GlossaryRename:      keybind.NewBinding(keybind.WithKeys("R"), keybind.WithHelp("R", "rename entry")),
		GlossaryRemove:      keybind.NewBinding(keybind.WithKeys("D"), keybind.WithHelp("D", "remove register entry")),
		GlossaryJump:        keybind.NewBinding(keybind.WithKeys("O"), keybind.WithHelp("O", "open in its project")),
		GlossaryMarker:      keybind.NewBinding(keybind.WithKeys("m"), keybind.WithHelp("m", "marker to buffer")),
	}
}

var keys = newKeyMap()

// helpGroup is one titled block of the help overlay; views names the screens it shows in, nil all.
type helpGroup struct {
	title    string
	views    []screenKind
	bindings []keybind.Binding
}

// helpGroups is the structure of the help overlay: every binding of the map appears in exactly
// one group. Send and Copy act in every view (handleKey), so they stand in Global.
func (k keyMap) helpGroups() []helpGroup {
	search, buffer, gloss := []screenKind{screenSearch}, []screenKind{screenSearch, screenBuffer}, []screenKind{screenGlossary}
	return []helpGroup{
		{"Navigation", nil, []keybind.Binding{k.Up, k.Down, k.Top, k.Bottom, k.FocusIn, k.FocusOut, k.Search, k.Run, k.Back, k.Layout, k.BufferBack}},
		{"Detail", nil, []keybind.Binding{k.DetailUp, k.DetailDown}},
		{"Search", search, []keybind.Binding{k.Edit, k.Task}},
		{"Buffer", buffer, []keybind.Binding{k.BufferToggle, k.Note, k.Buffer, k.BufferDrop, k.BufferClear}},
		{"Text", nil, []keybind.Binding{k.TextSave, k.TextEdit}},
		{"Dialogs", nil, []keybind.Binding{k.Confirm, k.Cancel}},
		{"Global", nil, []keybind.Binding{k.Palette, k.Help, k.Quit, k.QuitNow, k.Send, k.Copy}},
		{"Index", nil, []keybind.Binding{k.Refresh}},
		{"Filters", nil, []keybind.Binding{k.Filter, k.FieldPrev, k.FieldNext, k.Open, k.Toggle, k.FilterClear}},
		{"Glossary", gloss, []keybind.Binding{k.NodeToggle, k.NodeOpen, k.NodeClose, k.GlossaryRename, k.GlossaryRemove, k.GlossaryMarker, k.GlossaryJump}},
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
