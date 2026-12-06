package tui

import (
	"time"

	"github.com/charmbracelet/bubbles/textinput"

	"github.com/rierek/okf-cli/go/internal/tui/theme"
)

// focusTarget is one target of the focus ring of a screen (focusStops).
type focusTarget int

const (
	focusQuery  focusTarget = iota // the query field, a text input
	focusFilter                    // the filter bar
	focusList                      // the results pane, the tree of the glossary
	focusDetail                    // the preview of search and buffer, the card fields of the glossary Preview pane
)

// overlayKind names the overlay on top of the screen. There is one overlay at a time; it captures
// every key until it closes.
type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayHelp
	overlayConfirm
	overlayText
	overlayFilterMenu   // value menu of the focused filter field
	overlayRoot         // root menu
	overlayAgents       // agent picker of the hand-off
	overlayPalette      // command center
	overlayValueMenu    // value menu of a glossary card (Status, Language-neutral)
	overlayFieldConfirm // confirmation of a card save that breaks another register
	overlayGlossary     // rename and remove dialogs of the glossary view
	overlayRefresh      // choice of the index to refresh
)

// screenKind is the screen under the overlays.
type screenKind int

const (
	screenSearch   screenKind = iota // query field, result list, detail pane
	screenBuffer                     // the session buffer
	screenTypes                      // the types of the catalogue and the concepts of each
	screenTags                       // the tags of the catalogue and the concepts of each
	screenGlossary                   // the register of the root as a tree, reached by the view key L or the command center
)

// model is the whole state of the TUI. Bubble Tea copies it on every message, so it holds values
// and small structs; Update returns the changed copy.
type model struct {
	root     string   // primary catalogue root, absolute: roots[0]; the glossary and every write use it
	roots    []string // selected catalogue roots, absolute, in selection order; roots[0] == root
	settings Settings

	width, height int

	focus   focusTarget
	query   textinput.Model
	search  searchState
	snap    snapshot // every concept of the root's search scope
	snapSeq int      // generation of the newest snapshot read; an answer of an older one is dropped
	layout  layoutMode

	screen    screenKind
	buf       buffer // the session buffer: kept across searches, filter changes and root changes
	bufCursor int    // entry under the cursor of screenBuffer

	bufScroll int // rows the buffer preview is scrolled down

	filters  filterState
	rootMenu rootMenu // state of overlayRoot

	overlay overlayKind
	help    helpState      // state of overlayHelp
	confirm confirmDialog  // dialog of overlayConfirm
	text    textOverlay    // box of overlayText
	agents  agentPicker    // state of overlayAgents
	palette paletteState   // state of overlayPalette
	tags    catalogueView  // state of screenTags
	types   catalogueView  // state of screenTypes
	gloss   glossaryView   // data and cursor of screenGlossary
	gdlg    glossaryDialog // state of overlayGlossary

	vmenu   valueMenu  // state of overlayValueMenu
	pending *fieldPlan // held plan of overlayFieldConfirm

	fieldScroll int // rows the findings of overlayFieldConfirm are scrolled down

	lexical, semantic indexDot // the two index dots of the header
	refreshKeyVar     string   // variable the semantic endpoint lacks, read when the refresh dialog opens

	warned map[string]bool // search warnings already toasted this session

	toast           *toastState
	toastSeqCounter int
	handoffBusy     bool // a hand-off resolves or sends off the UI loop
	writing         bool // a register write runs off the UI loop: no second write, no quit

	now func() time.Time // the clock of the toast debounce; a test sets a fake one
}

// newModel builds the model of the search screen on root: the query field is focused. A non-nil
// settingsErr (an invalid [tui] section, see LoadSettings) becomes a sticky error toast.
func newModel(root string, settings Settings, settingsErr error) model {
	q := textinput.New()
	q.Prompt = "/ "
	q.Placeholder = "query"
	q.PromptStyle = theme.Accent
	q.PlaceholderStyle = theme.Placeholder
	q.Focus()
	m := model{now: time.Now, gloss: glossaryView{input: newGlossaryInput()}, tags: newCatalogueView(), types: newCatalogueView(), root: root, roots: []string{root}, settings: settings, focus: focusQuery, query: q, search: newSearchState(), snapSeq: 1, warned: map[string]bool{}}
	m.lexical.checking, m.semantic.checking = true, true // Init starts both checks
	if settingsErr != nil {
		m, _ = m.showToast(toastError, "Invalid [tui] settings, defaults in use", settingsErr.Error(), true)
	}
	return m
}

// inInput reports whether the focus sits in a text input, where letter keys type instead of
// acting.
func (m model) inInput() bool { return m.focus == focusQuery }
