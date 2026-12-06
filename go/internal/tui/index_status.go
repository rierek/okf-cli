// The two index dots of the header and the refresh of both indexes, over every selected root. The
// checks and the builds are tea.Cmds, so they run off the UI loop; their results come back as
// messages that carry the roots they ran for, and a result for a selection that is no longer
// active is dropped.

package tui

import (
	"fmt"
	"io"
	"slices"

	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rierek/okf-cli/go/internal/fts"
	"github.com/rierek/okf-cli/go/internal/semantic"
	"github.com/rierek/okf-cli/go/internal/tagvec"
	"github.com/rierek/okf-cli/go/internal/tui/theme"
)

// embedVectors is the embedding backend of the semantic refresh; tests replace it, so no test
// reaches the network.
var embedVectors = tagvec.Embed

// missingKeyVar is the environment variable the configured embedding endpoint needs and lacks.
// It is "" when the key is there, none is needed or the settings cannot be read: a check or
// refresh then reports the settings error.
func missingKeyVar() string {
	ep, err := tagvec.LoadEndpoint()
	if err != nil {
		return ""
	}
	return ep.MissingKey()
}

// indexKind names one of the two indexes.
type indexKind int

const (
	indexLexical indexKind = iota
	indexSemantic
)

func (k indexKind) label() string {
	if k == indexLexical {
		return "lexical"
	}
	return "semantic"
}

// indexState is the colour of a dot: grey unknown or unavailable, green current, yellow stale
// (lexical) or partial (semantic), red absent.
type indexState int

const (
	indexUnknown indexState = iota
	indexCurrent
	indexStale
	indexAbsent
)

func (s indexState) color() lipgloss.Color {
	switch s {
	case indexCurrent:
		return theme.Ok
	case indexStale:
		return theme.Warn
	case indexAbsent:
		return theme.Danger
	}
	return theme.Overlay
}

// glyph is a shape per state, so the state reads without colour (VIS-9).
func (s indexState) glyph() string {
	switch s {
	case indexCurrent:
		return "●"
	case indexStale:
		return "◐"
	case indexAbsent:
		return "○"
	}
	return "·"
}

// indexDot is one dot: its state and whether a check or a refresh of that index is running.
type indexDot struct {
	state indexState
	busy  bool // a refresh (or the planning of one) of this index is running

	checking bool // a check is running; a refresh waits for it
}

// dot returns the dot of kind k for update.
func (m *model) dot(k indexKind) *indexDot {
	if k == indexLexical {
		return &m.lexical
	}
	return &m.semantic
}

// indexCheckedMsg is the result of a check of one index.
type indexCheckedMsg struct {
	roots string // rootsKey of the roots checked
	kind  indexKind
	state indexState
	err   error
}

// indexRefreshedMsg is the end of a refresh. left counts concepts a semantic refresh could not
// embed. chain asks for the semantic refresh after a lexical one.
type indexRefreshedMsg struct {
	chain bool
	roots string // rootsKey of the roots refreshed
	kind  indexKind
	left  int
	err   error
}

// semanticPlanMsg is the number of concepts a semantic refresh would embed.
type semanticPlanMsg struct {
	roots   string // rootsKey of the roots counted
	pending int
	err     error
}

// checkIndex checks one index of every root of roots; the dot shows the worst state (absent worse
// than stale worse than current) and the first error.
func checkIndex(roots []string, k indexKind) tea.Cmd {
	return func() tea.Msg {
		msg := indexCheckedMsg{roots: rootsKey(roots), kind: k}
		if k == indexSemantic && missingKeyVar() != "" { // the semantic index cannot be used or refreshed without the key
			return msg
		}
		for _, r := range roots {
			st, err := indexStateOf(r, k)
			if err != nil {
				msg.err = inRoot(roots, r, err)
				return msg
			}
			msg.state = max(msg.state, st)
		}
		return msg
	}
}

// indexStateOf is the state of index k of root.
func indexStateOf(root string, k indexKind) (indexState, error) {
	if k == indexLexical {
		st, err := fts.Status(root)
		return map[fts.State]indexState{fts.Absent: indexAbsent, fts.Stale: indexStale, fts.Current: indexCurrent}[st], err
	}
	cov, ok, err := semantic.Coverage(root)
	switch {
	case err != nil:
		return indexUnknown, err
	case !ok:
		return indexAbsent, nil
	case cov.Embedded < cov.Total:
		return indexStale, nil
	}
	return indexCurrent, nil
}

// checkIndexes checks both indexes of the selected roots.
func (m model) checkIndexes() tea.Cmd {
	return tea.Batch(checkIndex(m.roots, indexLexical), checkIndex(m.roots, indexSemantic))
}

// setRoots makes roots the selected roots, roots[0] the primary root, and rechecks both dots for
// them. The root switch of the TUI calls it.
func (m model) setRoots(roots []string) (model, tea.Cmd) {
	m.roots, m.root = roots, roots[0]
	m.lexical, m.semantic = indexDot{checking: true}, indexDot{checking: true}
	return m, m.checkIndexes()
}

// handleIndexChecked applies a check result: an error keeps the old state and shows a toast.
func (m model) handleIndexChecked(msg indexCheckedMsg) (tea.Model, tea.Cmd) {
	if msg.roots != rootsKey(m.roots) {
		return m, nil
	}
	d := m.dot(msg.kind)
	d.checking = false
	if msg.err != nil {
		return m.showToast(toastError, "Checking the "+msg.kind.label()+" index failed", msg.err.Error(), true)
	}
	d.state = msg.state
	return m, nil
}

// openRefresh opens the dialog that asks which index to refresh. The variable the semantic
// endpoint lacks is read once, when the dialog opens.
func (m model) openRefresh() (tea.Model, tea.Cmd) {
	m.overlay, m.refreshKeyVar = overlayRefresh, missingKeyVar()
	return m, nil
}

// keyRefresh handles input while the refresh dialog is open (full capture): l the lexical index,
// s the semantic one, r both. Both is the lexical rebuild, the snapshot reload, then the semantic
// plan; handleIndexRefreshed continues the chain.
func (m model) keyRefresh(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if keybind.Matches(msg, keys.Back) {
		m.overlay = overlayNone
		return m, nil
	}
	switch msg.String() {
	case "l":
		m.overlay = overlayNone
		return m.startLexical(false)
	case "s":
		m.overlay = overlayNone
		if v := m.refreshKeyVar; v != "" {
			return m.showToast(toastWarn, "Semantic index unavailable", v+" is not set", true)
		}
		return m.startSemanticPlan()
	case "r":
		m.overlay = overlayNone
		return m.startLexical(true)
	}
	return m, nil
}

// refreshBox is the refresh dialog: one line per choice, led by its key.
func (m model) refreshBox() string {
	semLine := theme.Accent.Render("s") + "  semantic index: embed the missing concepts"
	if v := m.refreshKeyVar; v != "" {
		semLine = theme.Placeholder.Render("s  semantic index: unavailable, " + v + " is not set")
	}
	body := "\n" + theme.Accent.Render("l") + "  lexical index: rebuild\n" + semLine + "\n" +
		theme.Accent.Render("r") + "  both: lexical, then semantic\n"
	footer := renderBindings([]keybind.Binding{relabel(keys.Back, "cancel")})
	return modalPanel("Refresh index", body, footer, m.modalWidth(modalSmall), theme.BorderFocus)
}

// running is the toast of a refresh that is already running.
func (m model) running(k indexKind) (model, tea.Cmd) {
	return m.showToast(toastWarn, "The "+k.label()+" index is busy", "A check or a refresh is still running.", false)
}

// startLexical rebuilds the FTS index of every selected root in turn off the UI loop, up to the
// first failure. chain continues with the semantic index once the build ends.
func (m model) startLexical(chain bool) (model, tea.Cmd) {
	if m.lexical.busy || m.lexical.checking {
		return m.running(indexLexical)
	}
	m.lexical.busy = true
	roots := slices.Clone(m.roots)
	run := func() tea.Msg {
		msg := indexRefreshedMsg{roots: rootsKey(roots), kind: indexLexical, chain: chain}
		for _, r := range roots {
			if _, err := fts.Refresh(r); err != nil {
				msg.err = inRoot(roots, r, err)
				break
			}
		}
		return msg
	}
	m, toast := m.showToast(toastInfo, "Rebuilding the lexical index…", "", false)
	return m, tea.Batch(toast, run)
}

// startSemanticPlan counts the concepts to embed in the selected roots; the confirm dialog
// follows. The caller has checked that the key of the configured endpoint is set.
func (m model) startSemanticPlan() (model, tea.Cmd) {
	if m.semantic.busy || m.semantic.checking {
		return m.running(indexSemantic)
	}
	m.semantic.busy = true
	roots := slices.Clone(m.roots)
	return m, func() tea.Msg {
		msg := semanticPlanMsg{roots: rootsKey(roots)}
		for _, r := range roots {
			n, err := semantic.Pending(r)
			if err != nil {
				msg.err = inRoot(roots, r, err)
				break
			}
			msg.pending += n
		}
		return msg
	}
}

// handleSemanticPlan opens the confirm dialog naming the number of concepts to embed. Nothing is
// embedded before the user confirms.
func (m model) handleSemanticPlan(msg semanticPlanMsg) (tea.Model, tea.Cmd) {
	if msg.roots != rootsKey(m.roots) {
		return m, nil
	}
	m.semantic.busy = false
	switch {
	case msg.err != nil:
		return m.showToast(toastError, "Semantic refresh failed", msg.err.Error(), true)
	case msg.pending == 0:
		return m.showToast(toastInfo, "Indexes current", "No concept to embed.", false)
	}
	ep, err := tagvec.LoadEndpoint()
	if err != nil {
		return m.showToast(toastError, "Semantic refresh failed", err.Error(), true)
	}
	// The answer arrives while the user works on. A confirm that pops up under typing or over an
	// open box could be answered by a stray key (and would drop a draft): offer it again with r.
	if m.overlay != overlayNone || m.focus == focusQuery || m.focus == focusFilter {
		return m.showToast(toastWarn, "Semantic index incomplete",
			fmt.Sprintf("%d concept(s) not embedded; press r, then s, to embed", msg.pending), true)
	}
	return m.openConfirm(confirmDialog{
		kind:  confirmSemanticRefresh,
		title: "Embed concepts?",
		body:  fmt.Sprintf("Embed %d concept(s) with %s?\nTheir text goes to %s.", msg.pending, ep.Model, ep.URL),
		yes:   "embed",
	}), nil
}

// startSemantic embeds the missing concepts of every selected root in turn off the UI loop, up to
// the first failure, after the user confirmed.
func (m model) startSemantic() (model, tea.Cmd) {
	if m.semantic.busy || m.semantic.checking {
		return m.running(indexSemantic)
	}
	m.semantic.busy = true
	roots := slices.Clone(m.roots)
	run := func() tea.Msg {
		msg := indexRefreshedMsg{roots: rootsKey(roots), kind: indexSemantic}
		for _, r := range roots {
			_, left, err := semantic.Refresh(r, embedVectors, io.Discard)
			if err != nil {
				msg.err = inRoot(roots, r, err)
				break
			}
			msg.left += left
		}
		return msg
	}
	m, toast := m.showToast(toastInfo, "Embedding the missing concepts…", "", false)
	return m, tea.Batch(toast, run)
}

// handleIndexRefreshed ends a refresh. A failure keeps the dot as it was and shows the error; a
// success rechecks the index, which sets the dot.
func (m model) handleIndexRefreshed(msg indexRefreshedMsg) (tea.Model, tea.Cmd) {
	if msg.roots != rootsKey(m.roots) {
		return m, nil
	}
	label := msg.kind.label()
	if msg.err != nil {
		m.dot(msg.kind).busy = false
		return m.showToast(toastError, "Refreshing the "+label+" index failed", msg.err.Error(), true)
	}
	title, kind, ctx := "The "+label+" index is refreshed", toastInfo, ""
	if msg.left > 0 {
		title, kind = "The semantic index is incomplete", toastWarn
		ctx = fmt.Sprintf("%d concept(s) stayed unembedded, refresh again", msg.left)
	}
	m, toast := m.showToast(kind, title, ctx, false)
	m.dot(msg.kind).busy, m.dot(msg.kind).checking = false, true
	cmds := []tea.Cmd{toast, checkIndex(m.roots, msg.kind)}
	if msg.kind == indexLexical {
		var load tea.Cmd
		m, load = m.reloadSnapshot()
		cmds = append(cmds, load)
		if msg.chain {
			if v := missingKeyVar(); v != "" {
				m, toast = m.showToast(toastWarn, "Lexical index rebuilt", "Semantic skipped: "+v+" is not set", true)
				cmds = append(cmds, toast)
			} else {
				var plan tea.Cmd
				m, plan = m.startSemanticPlan()
				cmds = append(cmds, plan)
			}
		}
	}
	return m, tea.Batch(cmds...)
}

// dots renders the two labelled dots of the header. A running check or refresh shows …
func (m model) dots() string {
	one := func(k indexKind, d indexDot) string {
		glyph := d.state.glyph()
		if d.busy || d.checking {
			glyph = "…"
		}
		return theme.Label.Render(k.label()) + " " + lipgloss.NewStyle().Foreground(d.state.color()).Render(glyph)
	}
	return one(indexLexical, m.lexical) + "  " + one(indexSemantic, m.semantic)
}
