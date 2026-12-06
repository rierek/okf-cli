package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	keybind "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/rierek/okf-cli/go/internal/find"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/tui/theme"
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
	mode   string // "lexical" or "semantic": the kind of the search the hits answer; "" for a listing without query
	hits   []find.Hit
	total  int      // the hits the query and the filters select (a query search: at most searchLimit per root, as find.Search cuts); hits holds the first searchLimit of them
	ids    []string // fileID of every hit, in order: the identity the buffer matches on
	cursor int

	detailScroll int // rows the detail pane is scrolled down
}

// snapshot is every concept of the search scope of the selected roots, listed once: the answer of
// an empty query and the source of the menu values and of the Tags and Types views.
type snapshot struct {
	hits   []find.Hit
	loaded bool
	err    error // the newest read failed; set while no snapshot is loaded
}

// snapshotMsg is the answer of the snapshot read of generation seq.
type snapshotMsg struct {
	seq      int
	roots    string // rootsKey of the roots read
	hits     []find.Hit
	warnings []string // the roots that could not be read while another could
	err      error    // no root could be read
}

// liveSearchMsg fires liveSearchDelay after the query field changed to query.
type liveSearchMsg struct {
	typed int
	query string
}

// searchDoneMsg is the answer of the search of generation seq; total is the number of hits the
// query and the filters select, result.Hits at most searchLimit of them.
type searchDoneMsg struct {
	seq     int
	query   string
	result  *find.Result
	total   int
	lexical bool // the search ran the lexical index only
	err     error
}

// loadSnapshot lists the concepts of roots off the UI loop; seq is the generation it answers. The
// concepts of several roots are one list in title order (unionByTitle). A root that cannot be read
// is a warning while another can, the error when none can.
func loadSnapshot(roots []string, seq int) tea.Cmd {
	return func() tea.Msg {
		lists, warnings, err := perRoot(roots, "reading", func(r string) ([]find.Hit, []string, error) {
			hits, err := find.List(r, nil)
			return hits, nil, err
		})
		return snapshotMsg{seq: seq, roots: rootsKey(roots), hits: unionByTitle(lists), warnings: warnings, err: err}
	}
}

// perRoot runs one for every root of roots and keeps the hit lists of the roots that answered, in
// root order, and their warnings, each once. A root that fails adds the warning "<verb> <root>
// failed: <error>"; err is the first failure, set only when every root failed.
func perRoot(roots []string, verb string, one func(root string) ([]find.Hit, []string, error)) (lists [][]find.Hit, warnings []string, err error) {
	warn := func(text string) {
		if !slices.Contains(warnings, text) {
			warnings = append(warnings, text)
		}
	}
	for _, r := range roots {
		hits, notes, rootErr := one(r)
		if rootErr != nil {
			if err == nil {
				err = inRoot(roots, r, rootErr)
			}
			warn(verb + " " + tildePath(r) + " failed: " + rootErr.Error())
			continue
		}
		lists = append(lists, hits)
		for _, n := range notes {
			warn(n)
		}
	}
	if len(lists) == 0 {
		return nil, nil, err
	}
	return lists, warnings, nil
}

// unionByTitle is the hit lists of several roots, each in title order (find.List), as one list in
// title order; a concept two roots share (nested or linked roots) is listed once.
func unionByTitle(lists [][]find.Hit) []find.Hit {
	if len(lists) == 1 {
		return lists[0]
	}
	var all []find.Hit
	seen := map[string]bool{}
	for _, l := range lists {
		for _, h := range l {
			if id := fileID(h.Abs); !seen[id] {
				seen[id] = true
				all = append(all, h)
			}
		}
	}
	sortByTitle(all)
	return all
}

// inRoot names the root r of an error when several roots are selected.
func inRoot(roots []string, r string, err error) error {
	if len(roots) == 1 {
		return err
	}
	return fmt.Errorf("%s: %w", tildePath(r), err)
}

// sortByTitle sorts hits by title, case-folded, as find.List does; equal titles keep their order.
func sortByTitle(hits []find.Hit) {
	slices.SortStableFunc(hits, func(a, b find.Hit) int {
		return strings.Compare(pytext.Casefold(a.Title), pytext.Casefold(b.Title))
	})
}

// mergeByRank mixes the ranked hit lists of several roots into one list of at most limit hits:
// rank 0 of every list in root order, then rank 1, and so on; a concept already taken is skipped.
// Hits carry no score and the scores of two indexes do not compare, so the rank is the fair mix.
func mergeByRank(lists [][]find.Hit, limit int) []find.Hit {
	if len(lists) == 1 {
		n := min(len(lists[0]), limit)
		return lists[0][:n:n]
	}
	var out []find.Hit
	seen := map[string]bool{}
	for rank := 0; ; rank++ {
		more := false
		for _, l := range lists {
			if rank >= len(l) {
				continue
			}
			if len(out) == limit {
				return out
			}
			more = true
			if id := fileID(l[rank].Abs); !seen[id] {
				seen[id] = true
				out = append(out, l[rank])
			}
		}
		if !more {
			return out
		}
	}
}

// reloadSnapshot starts a new snapshot read; the answer of an older read is dropped.
func (m model) reloadSnapshot() (model, tea.Cmd) {
	m.snapSeq++
	return m, loadSnapshot(m.roots, m.snapSeq)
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
		Provenance: h.Provenance, Tier: h.Tier, Staleness: h.Staleness,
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
// same facade `okf find --where` uses; a compile failure comes back as the search's error. Each
// selected root is searched: a query mixes the hits by rank (mergeByRank), a listing orders them
// by title (unionByTitle); a root that fails is a warning while another answers, the error when
// none does.
func (m model) runSearch(query string, lexical bool) (model, tea.Cmd) {
	m.search.seq++
	m.search.asked = query
	expr := m.filters.expression()
	if query == "" && expr == nil {
		m.search.running = false
		if !m.snap.loaded {
			m.search.ran, m.search.query, m.search.mode = false, "", ""
			return m.showHits(nil, 0), nil
		}
		hits, total := capHits(m.snap.hits)
		m.search.ran, m.search.query, m.search.mode = true, "", ""
		return m.showHits(hits, total), nil
	}
	wasRunning := m.search.running
	m.search.running = true
	seq, roots := m.search.seq, slices.Clone(m.roots)
	run := func() tea.Msg {
		done := searchDoneMsg{seq: seq, query: query, lexical: lexical}
		lists, warnings, err := perRoot(roots, "search in", func(r string) ([]find.Hit, []string, error) {
			return searchRoot(r, query, expr, lexical)
		})
		if err != nil {
			done.err = err
			return done
		}
		var hits []find.Hit
		if query == "" { // a listing orders as the snapshot does
			hits, done.total = capHits(unionByTitle(lists))
		} else {
			n := 0
			for _, l := range lists {
				n += len(l)
			}
			hits, done.total = capHits(mergeByRank(lists, n))
		}
		done.result = &find.Result{Hits: hits, Warnings: warnings}
		return done
	}
	if wasRunning { // the spinner already ticks
		return m, run
	}
	return m, tea.Batch(run, m.search.spinner.Tick)
}

// searchRoot runs one search of runSearch in root: a listing is every concept the filters select,
// in title order; a query the first searchLimit hits in rank order and the warnings of the ranking.
func searchRoot(root, query string, expr *string, lexical bool) ([]find.Hit, []string, error) {
	filters, err := find.Compile(root, expr, false)
	if err != nil {
		return nil, nil, err
	}
	if query == "" {
		all, err := find.List(root, filters)
		return all, nil, err
	}
	result, err := find.Search(root, find.Options{Query: query, Limit: searchLimit, Filters: filters, Lexical: lexical})
	if err != nil {
		return nil, nil, err
	}
	return result.Hits, result.Warnings, nil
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

// handleSnapshot keeps the listed concepts of the selected roots and, while no query or filter is
// set, lists them with the cursor and the detail scroll on the hit they were on. The menu values
// are read again from the new snapshot; a root that could not be read is a warning toast. A
// failure of every root keeps the old snapshot, if any, and shows an error toast; an answer of an
// older read is dropped.
func (m model) handleSnapshot(msg snapshotMsg) (model, tea.Cmd) {
	if msg.seq != m.snapSeq || msg.roots != rootsKey(m.roots) {
		return m, nil
	}
	if msg.err != nil {
		if !m.snap.loaded {
			m.snap.err = msg.err
		}
		return m.showToast(toastError, "Reading the catalogue failed", msg.err.Error(), false)
	}
	m.snap = snapshot{hits: msg.hits, loaded: true}
	m.filters.loaded = false
	if m.isFacet() {
		m = m.refreshFacet()
	}
	if m.search.asked != "" || m.filters.active() {
		return m.warnOnce(msg.warnings)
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
	m, toast := m.warnOnce(msg.warnings)
	return m, tea.Batch(cmd, toast)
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
	switch {
	case msg.query == "":
		m.search.mode = ""
	case msg.lexical:
		m.search.mode = "lexical"
	default:
		m.search.mode = "semantic"
	}
	m = m.showHits(msg.result.Hits, msg.total)
	return m.warnOnce(msg.result.Warnings)
}

// warnOnce shows warnings as one warning toast: the ranking note never, any other text once per
// session.
func (m model) warnOnce(warnings []string) (model, tea.Cmd) {
	var w []string
	for _, text := range warnings {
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

// focusHit resets the detail scroll.
func (m model) focusHit() model {
	m.search.detailScroll = 0
	return m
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
// disk: description, tags, type and status. The list order, the cursor and the detail
// scroll stay; a file gone or unreadable keeps the old row and says so in a toast. The snapshot
// takes the edit too, so the empty query, the filters and the Tags and Types views show it.
func (m model) handleFileEdited(msg fileEditedMsg) (model, tea.Cmd) {
	m = m.reloadInSnapshot(msg.path)
	i := slices.IndexFunc(m.search.hits, func(h find.Hit) bool { return h.Abs == msg.path })
	var reloadErr error
	if i >= 0 {
		var fresh find.Hit
		if fresh, reloadErr = find.Reload(rootOf(msg.path, m.roots), m.search.hits[i], m.search.query); reloadErr == nil {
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
	fresh, err := find.Reload(rootOf(abs, m.roots), m.snap.hits[i], "")
	if err != nil {
		return m
	}
	hits := slices.Clone(m.snap.hits) // the list of earlier copies of the model aliases the old slice
	hits[i] = fresh
	sortByTitle(hits)
	m.snap.hits = hits
	m.filters.loaded = false
	if m.isFacet() {
		m = m.refreshFacet()
	}
	return m
}
