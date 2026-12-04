package tui

import (
	"slices"
	"strings"
	"time"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/find"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// searchLimit is the number of hits one search lists (SPEC D6). The list scrolls client-side.
const searchLimit = 50

// liveSearchDelay is the pause in typing after which the query field searches (SRC-1).
const liveSearchDelay = 150 * time.Millisecond

// searchState is the search of the screen: the running search and the hits of the last finished one.
type searchState struct {
	seq     int // generation of the newest search; an answer of an older one is dropped
	typed   int // generation of the query field's text; a live-search tick of an older one is dropped
	running bool
	asked   string // the query of the newest search, started or finished; a filter change reruns it
	spinner spinner.Model

	ran    bool   // a search has answered: an empty list means "no hits", not "still reading"
	query  string // the query the hits answer
	hits   []find.Hit
	total  int      // the hits the query and the filters select (a query search: at most searchLimit, as find.Search cuts); hits holds the first searchLimit of them
	ids    []string // fileID of every hit, in order: the identity the buffer matches on
	cursor int

	headings     []catalogue.Heading // H2 and H3 of the focused hit, in document order
	detailScroll int                 // rows the detail pane is scrolled down
}

// snapshot is every concept of a root's search scope, listed once: the answer of an empty query
// and the source of the menu values and of the Tags and Types views.
type snapshot struct {
	root   string
	hits   []find.Hit
	loaded bool
	err    error // the newest read failed; set while no snapshot is loaded
}

// snapshotMsg is the answer of the snapshot read of generation seq.
type snapshotMsg struct {
	seq  int
	root string
	hits []find.Hit
	err  error
}

// liveSearchMsg fires liveSearchDelay after the query field changed to query.
type liveSearchMsg struct {
	typed int
	query string
}

// searchDoneMsg is the answer of the search of generation seq; total is the number of hits the
// query and the filters select, result.Hits at most searchLimit of them.
type searchDoneMsg struct {
	seq    int
	query  string
	result *find.Result
	total  int
	err    error
}

// loadSnapshot lists the concepts of root off the UI loop; seq is the generation it answers.
func loadSnapshot(root string, seq int) tea.Cmd {
	return func() tea.Msg {
		hits, err := find.List(root, nil)
		return snapshotMsg{seq: seq, root: root, hits: hits, err: err}
	}
}

// reloadSnapshot starts a new snapshot read; the answer of an older read is dropped.
func (m model) reloadSnapshot() (model, tea.Cmd) {
	m.snapSeq++
	return m, loadSnapshot(m.root, m.snapSeq)
}

// capHits is the first searchLimit of hits, and the number of hits there are.
func capHits(hits []find.Hit) ([]find.Hit, int) {
	n := min(len(hits), searchLimit)
	return hits[:n:n], len(hits)
}

func newSearchState() searchState {
	return searchState{spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(theme.Accent))}
}

// entryOf snapshots hit h as a buffer entry.
func entryOf(h find.Hit) bufferEntry {
	e := previewOf(h)
	e.id = fileID(h.Abs)
	return e
}

// previewOf is entryOf without the identity, which costs a file system call: enough to draw a
// preview.
func previewOf(h find.Hit) bufferEntry {
	return bufferEntry{
		Abs: h.Abs, Ref: h.Path, Title: h.Title, Type: h.Type, Bundle: h.Bundle,
		Tags: slices.Clone(h.Tags), Description: h.Description,
		Snippet: h.Snippet, Provenance: h.Provenance, Tier: h.Tier, Staleness: h.Staleness,
		Status: h.Status, SupersededBy: h.SupersededBy, VerifiedBeforeChange: h.VerifiedBeforeChange,
	}
}

// hitIDs are the identities of hits, in order.
func hitIDs(hits []find.Hit) []string {
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = fileID(h.Abs)
	}
	return ids
}

// focused is the hit under the cursor, nil without hits.
func (s searchState) focused() *find.Hit {
	if s.cursor < 0 || s.cursor >= len(s.hits) {
		return nil
	}
	return &s.hits[s.cursor]
}

// startSearch runs the query field's text as a search with the full ranking, the hybrid search
// when a semantic index exists; a blank query lists the concepts. Focus moves to the list; `/`
// brings it back to the query field.
func (m model) startSearch() (model, tea.Cmd) {
	m.search.typed++ // a live search still pending is obsolete
	m = m.focusBody()
	m.query.Blur()
	return m.runSearch(strings.TrimSpace(m.query.Value()), false)
}

// runSearch lists the hits of query under the chosen filters. A blank query without a filter is
// the snapshot, shown at once. Any other search runs off the UI loop, so the program keeps
// reacting to keys while it runs: lexical searches the lexical index only, the typing search;
// otherwise the semantic index joins when there is one. The filter expression is compiled by the
// same facade `okf find --where` uses; a compile failure comes back as the search's error.
func (m model) runSearch(query string, lexical bool) (model, tea.Cmd) {
	m.search.seq++
	m.search.asked = query
	expr := m.filters.expression()
	if query == "" && expr == nil {
		m.search.running = false
		if !m.snap.loaded {
			m.search.ran, m.search.query = false, ""
			return m.showHits(nil, 0), nil
		}
		hits, total := capHits(m.snap.hits)
		m.search.ran, m.search.query = true, ""
		return m.showHits(hits, total), nil
	}
	wasRunning := m.search.running
	m.search.running = true
	seq, root := m.search.seq, m.root
	run := func() tea.Msg {
		filters, err := find.Compile(root, expr, false)
		if err != nil {
			return searchDoneMsg{seq: seq, query: query, err: err}
		}
		if query == "" {
			all, err := find.List(root, filters)
			hits, total := capHits(all)
			return searchDoneMsg{seq: seq, query: query, result: &find.Result{Hits: hits}, total: total, err: err}
		}
		result, err := find.Search(root, find.Options{Query: query, Limit: searchLimit, Filters: filters, Lexical: lexical})
		total := 0
		if result != nil {
			total = len(result.Hits)
		}
		return searchDoneMsg{seq: seq, query: query, result: result, total: total, err: err}
	}
	if wasRunning { // the spinner already ticks
		return m, run
	}
	return m, tea.Batch(run, m.search.spinner.Tick)
}

// showHits makes hits the list, the cursor on the first.
func (m model) showHits(hits []find.Hit, total int) model {
	m.search.hits, m.search.total, m.search.cursor = hits, total, 0
	m.search.ids = hitIDs(hits)
	return m.focusHit()
}

// handleLiveSearch runs the text of the query field lexically once typing paused: the hybrid
// search waits for enter, as it calls the embedding endpoint. A text that is the query of the
// newest search already starts nothing.
func (m model) handleLiveSearch(msg liveSearchMsg) (model, tea.Cmd) {
	if msg.typed != m.search.typed || msg.query == m.search.asked {
		return m, nil
	}
	return m.runSearch(msg.query, true)
}

// handleSnapshot keeps the listed concepts of the active root and, while no query or filter is
// set, lists them with the cursor and the detail scroll on the hit they were on. The menu values
// are read again from the new snapshot. A failure keeps the old snapshot, if any, and shows an
// error toast; an answer of an older read is dropped.
func (m model) handleSnapshot(msg snapshotMsg) (model, tea.Cmd) {
	if msg.seq != m.snapSeq || msg.root != m.root {
		return m, nil
	}
	if msg.err != nil {
		if !m.snap.loaded {
			m.snap.err = msg.err
		}
		return m.showToast(toastError, "Reading the catalogue failed", msg.err.Error(), false)
	}
	m.snap = snapshot{root: msg.root, hits: msg.hits, loaded: true}
	m.filters.loaded = false
	if m.isFacet() {
		m = m.refreshFacet()
	}
	if m.search.asked != "" || m.filters.active() {
		return m, nil
	}
	var at string
	if h := m.search.focused(); h != nil {
		at = h.Abs
	}
	scroll := m.search.detailScroll
	m, cmd := m.runSearch("", false)
	if i := slices.IndexFunc(m.search.hits, func(h find.Hit) bool { return h.Abs == at }); i >= 0 && at != "" {
		m.search.cursor = i
		m = m.focusHit()
		m.search.detailScroll = scroll
	}
	return m, cmd
}

// resetSearch forgets the query, the hits and the running search of the old root; the generations
// go on, so an answer or a tick of the old root is dropped.
func (m model) resetSearch() model {
	seq, typed := m.search.seq+1, m.search.typed+1
	m.search = newSearchState()
	m.search.seq, m.search.typed = seq, typed
	m.query.SetValue("")
	return m
}

// handleSearchDone replaces the list with the answer of the newest search, shows the warnings of
// the ranking as a toast (the ranking note never, any other text once per session) and reports a failure as an error toast.
func (m model) handleSearchDone(msg searchDoneMsg) (model, tea.Cmd) {
	if msg.seq != m.search.seq {
		return m, nil
	}
	m.search.running = false
	if msg.err != nil {
		return m.showToast(toastError, "Search failed", msg.err.Error(), false)
	}
	m.search.ran, m.search.query = true, msg.query
	m = m.showHits(msg.result.Hits, msg.total)
	var w []string // the ranking note is not shown, any other warning once per session
	for _, text := range msg.result.Warnings {
		if text != find.NoteSemanticOwns && !m.warned[text] {
			m.warned[text] = true
			w = append(w, text)
		}
	}
	if len(w) > 0 {
		return m.showToast(toastWarn, w[0], strings.Join(w[1:], " · "), false)
	}
	return m, nil
}

// moveCursor puts the cursor on hit i (clamped) and loads what the detail pane shows of it.
func (m model) moveCursor(i int) model {
	if len(m.search.hits) == 0 {
		return m
	}
	m.search.cursor = min(max(i, 0), len(m.search.hits)-1)
	return m.focusHit()
}

// focusHit loads the H2 and H3 headings of the focused hit and resets the detail scroll.
func (m model) focusHit() model {
	m.search.detailScroll = 0
	m.search.headings = nil
	if hit := m.search.focused(); hit != nil {
		m.search.headings = headingsOf(hit.Abs)
	}
	return m
}

// headingsOf lists the H2 and H3 headings of the file at abs, as `okf toc <path> --level 0` lists
// them. A file that cannot be read has none.
func headingsOf(abs string) []catalogue.Heading {
	text, err := catalogue.ReadFile(abs)
	if err != nil {
		return nil
	}
	var hs []catalogue.Heading
	for _, h := range catalogue.IterHeadings(frontmatter.Read(text).Body) {
		if h.Level == 2 || h.Level == 3 {
			hs = append(hs, h)
		}
	}
	return hs
}

// handleSpinner advances the running indicator; it stops ticking when the search ends.
func (m model) handleSpinner(msg spinner.TickMsg) (model, tea.Cmd) {
	if !m.search.running {
		return m, nil
	}
	var cmd tea.Cmd
	m.search.spinner, cmd = m.search.spinner.Update(msg)
	return m, cmd
}

// keyList handles the keys of the focused list; ok is false for a key it does not own.
func (m model) keyList(msg tea.KeyMsg) (model, bool) {
	_, _, innerH := m.geometry()
	if scroll, ok := scrollKey(msg, m.search.detailScroll, len(m.detailRows(m.detailTextWidth())), innerH); ok {
		m.search.detailScroll = scroll
		return m, true
	}
	switch {
	case keybind.Matches(msg, keys.Up):
		return m.moveCursor(m.search.cursor - 1), true
	case keybind.Matches(msg, keys.Down):
		return m.moveCursor(m.search.cursor + 1), true
	case keybind.Matches(msg, keys.Top):
		return m.moveCursor(0), true
	case keybind.Matches(msg, keys.Bottom):
		return m.moveCursor(len(m.search.hits) - 1), true
	}
	return m, false
}

// keyPreview handles the keys of the focused preview: pgup and pgdn scroll a page, the cursor keys
// a line.
func (m model) keyPreview(msg tea.KeyMsg) model {
	_, _, innerH := m.geometry()
	n := len(m.detailRows(m.detailTextWidth()))
	if scroll, ok := scrollKey(msg, m.search.detailScroll, n, innerH); ok {
		m.search.detailScroll = scroll
	} else if scroll, ok := lineScrollKey(msg, m.search.detailScroll, n, innerH); ok {
		m.search.detailScroll = scroll
	}
	return m
}

// handleFileEdited shows an editor failure as an error toast, and reads the edited hit again from
// disk: description, tags, type, snippet and headings. The list order, the cursor and the detail
// scroll stay; a file gone or unreadable keeps the old row and says so in a toast. The snapshot
// takes the edit too, so the empty query, the filters and the Tags and Types views show it.
func (m model) handleFileEdited(msg fileEditedMsg) (model, tea.Cmd) {
	m = m.reloadInSnapshot(msg.path)
	i := slices.IndexFunc(m.search.hits, func(h find.Hit) bool { return h.Abs == msg.path })
	var reloadErr error
	if i >= 0 {
		var fresh find.Hit
		if fresh, reloadErr = find.Reload(m.root, m.search.hits[i], m.search.query); reloadErr == nil {
			m.search.hits = slices.Clone(m.search.hits) // earlier copies of the model keep their list
			m.search.hits[i] = fresh
			m.buf = m.buf.refresh(entryOf(fresh))
			if i == m.search.cursor {
				scroll := m.search.detailScroll
				m = m.focusHit()
				_, _, innerH := m.geometry()
				m.search.detailScroll = min(scroll, max(len(m.detailRows(m.detailTextWidth()))-innerH, 0))
			}
		}
	}
	switch {
	case msg.err != nil:
		return m.showToast(toastError, "Editor failed", msg.err.Error(), false)
	case reloadErr != nil:
		return m.showToast(toastError, "Hit not reloaded", reloadErr.Error(), false)
	}
	return m, nil
}

// reloadInSnapshot reads the concept at abs again into the snapshot, which stays in title order,
// and drops the menu values built from the old one. A concept it cannot read keeps its old entry.
func (m model) reloadInSnapshot(abs string) model {
	i := slices.IndexFunc(m.snap.hits, func(h find.Hit) bool { return h.Abs == abs })
	if i < 0 {
		return m
	}
	fresh, err := find.Reload(m.root, m.snap.hits[i], "")
	if err != nil {
		return m
	}
	hits := slices.Clone(m.snap.hits) // the list of earlier copies of the model aliases the old slice
	hits[i] = fresh
	slices.SortStableFunc(hits, func(a, b find.Hit) int {
		return strings.Compare(pytext.Casefold(a.Title), pytext.Casefold(b.Title))
	})
	m.snap.hits = hits
	m.filters.loaded = false
	if m.isFacet() {
		m = m.refreshFacet()
	}
	return m
}
