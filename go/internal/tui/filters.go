// The filters of the search: the bar's state, the menu values of the selected roots, the --where
// expression the TUI builds from the choices, and the keys of the bar and of its value menus.
// Pattern from lif internal/tui/box_filter_facets.go at commit 2056715, adapted: the facets are
// okf's, a choice reruns the search, and the expression goes to the where compiler.

package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	keybind "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/find"
	"github.com/rierek/okf-cli/go/internal/tui/theme"
)

// filterField is one field of the filter bar, left to right.
type filterField int

const (
	fieldRoot filterField = iota
	fieldBundle
	fieldType
	fieldTag
	fieldStatus
	fieldTier
	filterFieldCount
)

var filterLabels = [filterFieldCount]string{"Root", "Bundle", "Type", "Tag", "Status", "Tier"}

// whereFields are the --where fields the value fields map to; a bundle is a `path` prefix.
var whereFields = [filterFieldCount]string{fieldBundle: "path", fieldType: "type", fieldTag: "tag", fieldStatus: "status", fieldTier: "tier"}

// Values the spec fixes (§5.3, §5.4). The status menu lists them first, then every other status value
// the root holds, raw.
var (
	statusValues = []string{"draft", "stable", statusDeprecated}
	tierValues   = []string{"unverified", "machine-confirmed", "human-reviewed"}
)

// filterState is the filter bar: the focused field, the chosen values and the menu values.
type filterState struct {
	field    filterField                // the focused field of the bar
	selected [filterFieldCount][]string // chosen values per field, in menu order; the root is no filter
	options  [filterFieldCount][]string // the menu values of the selected roots
	loaded   bool                       // options hold the values of the selected roots
	cursor   int                        // the cursor of the open value menu, over the list the query leaves
	search   menuSearch                 // the query of the open value menu
	before   string                     // the expression when the open menu opened
}

// active reports whether any value is chosen.
func (f filterState) active() bool {
	for _, v := range f.selected {
		if len(v) > 0 {
			return true
		}
	}
	return false
}

// loadOptions reads the values the menus of roots offer: their search bundles, the types their
// TYPES.md register and the concepts of hits (the snapshot) use, the tags and the status values the
// concepts use, the spec status values first, and the fixed tier values. A value the where grammar
// cannot express (one that holds both quote kinds) is left out.
func loadOptions(roots []string, hits []find.Hit) (opts [filterFieldCount][]string, err error) {
	var bundles []string
	types, tags, statuses := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, root := range roots {
		searchBundles, err := catalogue.ListSearchBundles(root, false)
		if err != nil {
			return opts, inRoot(roots, root, err)
		}
		for _, b := range catalogue.BundleNames(searchBundles) {
			if !slices.Contains(bundles, b) {
				bundles = append(bundles, b)
			}
		}
		registered, err := catalogue.LoadTypes(root, "") // nil without TYPES.md
		if err != nil {
			return opts, inRoot(roots, root, err)
		}
		for t := range registered {
			types[t] = true
		}
	}
	for _, h := range hits {
		if h.Type != "" {
			types[h.Type] = true
		}
		for _, tag := range h.Tags {
			tags[tag] = true
		}
		if h.Status != "" {
			statuses[h.Status] = true
		}
	}
	opts[fieldBundle] = expressible(bundles)
	opts[fieldType] = expressible(sortedKeys(types))
	opts[fieldTag] = expressible(sortedKeys(tags))
	opts[fieldStatus], opts[fieldTier] = expressible(statusOptions(statuses)), tierValues
	return opts, nil
}

// statusOptions are the spec status values followed by the other values found, sorted.
func statusOptions(found map[string]bool) []string {
	extra := map[string]bool{}
	for v := range found {
		if !slices.Contains(statusValues, v) {
			extra[v] = true
		}
	}
	return append(slices.Clone(statusValues), sortedKeys(extra)...)
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func expressible(values []string) []string {
	return slices.DeleteFunc(slices.Clone(values), func(v string) bool {
		return strings.Contains(v, `"`) && strings.Contains(v, `'`)
	})
}

// ensureOptions loads the menu values of the selected roots once; a failure is an error toast and the
// menus stay empty until the next try. Before the snapshot is read it shows an info toast and
// loads nothing.
func (m model) ensureOptions() (model, tea.Cmd) {
	if m.filters.loaded {
		return m, nil
	}
	if !m.snap.loaded {
		if m.snap.err != nil {
			return m.showToast(toastError, "Catalogue not read", m.snap.err.Error(), false)
		}
		return m.showToast(toastInfo, "Reading the catalogue…", "", false)
	}
	opts, err := loadOptions(m.roots, m.snap.hits)
	if err != nil {
		return m.showToast(toastError, "Reading the filter values failed", err.Error(), false)
	}
	m.filters.options, m.filters.loaded = opts, true
	return m, nil
}

// reselect sets the chosen values of field to the menu values that are on, in menu order, with
// toggle flipped when it is not empty.
func (f filterState) reselect(field filterField, toggle string) filterState {
	var out []string
	for _, o := range f.options[field] {
		on := slices.Contains(f.selected[field], o)
		if o == toggle {
			on = !on
		}
		if on {
			out = append(out, o)
		}
	}
	f.selected[field] = out
	return f
}

// quoteValue is v as a --where value: bare when the grammar allows it, else quoted with the quote
// kind v does not hold.
func quoteValue(v string) string {
	plain := v != "" && v != "and" && v != "or" && v != "not" && v != "in"
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:", r)) {
			plain = false
		}
	}
	switch {
	case plain:
		return v
	case strings.Contains(v, `"`):
		return "'" + v + "'"
	}
	return `"` + v + `"`
}

// expression is the --where expression of the chosen values: a bundle is `path ~ <bundle>/`, the
// values of one field are ORed, the fields are ANDed. Nil without a choice.
func (f filterState) expression() *string {
	var groups []string
	for field := fieldBundle; field < filterFieldCount; field++ {
		var terms []string
		for _, v := range f.selected[field] {
			if field == fieldBundle {
				terms = append(terms, "path ~ "+quoteValue(v+"/"))
			} else {
				terms = append(terms, whereFields[field]+" = "+quoteValue(v))
			}
		}
		switch len(terms) {
		case 0:
		case 1:
			groups = append(groups, terms[0])
		default:
			groups = append(groups, "("+strings.Join(terms, " or ")+")")
		}
	}
	if len(groups) == 0 {
		return nil
	}
	expr := strings.Join(groups, " and ")
	return &expr
}

// exprText is the expression as text, "" without a choice.
func (f filterState) exprText() string {
	if e := f.expression(); e != nil {
		return *e
	}
	return ""
}

// clearFilters drops every chosen value but keeps the root, and reruns the search.
func (m model) clearFilters() (model, tea.Cmd) {
	if !m.filters.active() {
		return m, nil
	}
	m.filters.selected = [filterFieldCount][]string{}
	return m.rerun()
}

// applyFacet makes v the only chosen value of field f, the other fields keep their choice, and
// shows the search with it: a click on a tag or a type of the tags and types views. A value the
// filter menu does not offer (one the where grammar cannot express) cannot be a filter and stays a
// warning on the view.
func (m model) applyFacet(f filterField, v string) (model, tea.Cmd) {
	next, toast := m.ensureOptions()
	if !next.filters.loaded {
		return next, toast
	}
	chosen := next.filters // checked on a copy: a refused value leaves the choice as it was
	chosen.selected[f] = nil
	chosen = chosen.reselect(f, v)
	if !slices.Contains(chosen.selected[f], v) {
		return next.showToast(toastWarn, "Cannot filter by "+v, "", false)
	}
	next.filters = chosen
	next, _ = next.showView(screenSearch)
	return next.rerun()
}

// rerun runs the newest query again, with the current filters.
func (m model) rerun() (model, tea.Cmd) {
	return m.runSearch(m.search.asked, false)
}

// keyFilterBar handles a key while the filter bar has the focus: left and right (h, l) move
// between the fields, enter opens the menu of the focused field. tab and shift+tab step the focus
// ring and the global keys, esc among them, act before.
func (m model) keyFilterBar(msg tea.KeyMsg) (model, tea.Cmd) {
	switch {
	case keybind.Matches(msg, keys.FieldPrev):
		m.filters.field = max(m.filters.field-1, 0)
	case keybind.Matches(msg, keys.FieldNext):
		m.filters.field = min(m.filters.field+1, filterFieldCount-1)
	case keybind.Matches(msg, keys.Open):
		return m.openFilterField()
	}
	return m, nil
}

// openFilterField opens the root menu for the root field, the value menu for the others. A field
// without values opens nothing and says so.
func (m model) openFilterField() (model, tea.Cmd) {
	if m.filters.field == fieldRoot {
		return m.openRootMenu()
	}
	m, toast := m.ensureOptions()
	field := m.filters.field
	if len(m.filters.options[field]) == 0 {
		if toast != nil || !m.filters.loaded {
			return m, toast
		}
		return m.showToast(toastInfo, "No "+strings.ToLower(filterLabels[field])+" values in this root", "", false)
	}
	m.filters.cursor, m.filters.search = 0, menuSearch{}
	m.filters.before = m.filters.exprText()
	m.overlay = overlayFilterMenu
	return m, nil
}

// keyFilterMenu handles input while a value menu is open (full capture): printable keys type a
// query that narrows the list, up and down (shift+tab, tab) move the cursor, space and enter flip
// the value under it, ctrl+x clears every filter, esc clears a query or else closes the menu and
// reruns the search when the choice changed. The cursor indexes the list the query leaves.
func (m model) keyFilterMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	field := m.filters.field
	if search, before, handled := m.filters.search.edit(msg); handled {
		m.filters.search = search
		if search.query != before {
			m.filters.cursor = 0
		}
		return m, nil
	}
	visible := m.filters.visible()
	switch {
	case keybind.Matches(msg, keys.ArrowUp), keybind.Matches(msg, keys.FocusOut):
		m.filters.cursor = max(m.filters.cursor-1, 0)
	case keybind.Matches(msg, keys.ArrowDown), keybind.Matches(msg, keys.FocusIn):
		m.filters.cursor = max(min(m.filters.cursor+1, len(visible)-1), 0)
	case keybind.Matches(msg, keys.Toggle), keybind.Matches(msg, keys.Open):
		if m.filters.cursor < len(visible) {
			m.filters = m.filters.reselect(field, visible[m.filters.cursor])
		}
	case keybind.Matches(msg, keys.MenuClear):
		m.filters.selected = [filterFieldCount][]string{}
	case keybind.Matches(msg, keys.Back):
		m.overlay = overlayNone
		if m.filters.exprText() != m.filters.before {
			return m.rerun()
		}
	}
	return m, nil
}

// menuSearch is the query of a menu: the text the printable keys type, always on. It is shared by
// the value menus and the root menu.
type menuSearch struct{ query string }

// edit applies msg when the query owns it and reports the query before the key: a printable key
// appends, backspace deletes the last rune, esc clears a non-empty query. Every other key (arrows,
// tab, enter, space, ctrl+x, esc on an empty query) stays with the menu.
func (s menuSearch) edit(msg tea.KeyMsg) (menuSearch, string, bool) {
	before := s.query
	switch {
	case msg.Type == tea.KeyRunes:
		s.query += string(msg.Runes)
	case msg.Type == tea.KeyBackspace:
		if r := []rune(s.query); len(r) > 0 {
			s.query = string(r[:len(r)-1])
		}
	case keybind.Matches(msg, keys.Back) && s.query != "":
		s.query = ""
	default:
		return s, before, false
	}
	return s, before, true
}

// line renders the query line: the typed text with a caret, or a hint while it is empty.
func (s menuSearch) line() string {
	line := theme.Accent.Render("/ ") + theme.Header.Render(s.query) + theme.Accent.Render("▏")
	if s.query == "" {
		line += theme.Placeholder.Render("type to filter")
	}
	return line
}

// visible is the menu list of the focused field that the query leaves, in menu order.
func (f filterState) visible() []string {
	opts := f.options[f.field]
	if f.search.query == "" {
		return opts
	}
	return slices.DeleteFunc(slices.Clone(opts), func(o string) bool { return !fuzzyMatch(f.search.query, o) })
}

// menuToggle is the footer hint of the menus whose rows toggle with space or enter.
var menuToggle = keybind.NewBinding(keybind.WithKeys(" ", "enter"), keybind.WithHelp("space/enter", "toggle"))

// filterMenuBox renders the value menu of the focused field. The box is as wide as the longest
// option of the field and the footer need, up to the medium box; a longer
// option or query line ends in an ellipsis.
func (m model) filterMenuBox() string {
	field := m.filters.field
	opts := m.filters.options[field]
	visible := m.filters.visible()
	const rowChrome = 2 + 3 + 1 // cursor column, box, space
	footer := renderBindings([]keybind.Binding{menuToggle, relabel(keys.MenuClear, "clear"), relabel(keys.Back, "clear/close")})
	need := lipgloss.Width(footer)
	for _, o := range opts {
		need = max(need, rowChrome+lipgloss.Width(o))
	}
	w := m.modalWidthFor(need, modalMedium)
	rows := make([]string, len(visible))
	for i, o := range visible {
		box := theme.Dim.Render("[ ]")
		if slices.Contains(m.filters.selected[field], o) {
			box = theme.Accent.Render("[x]")
		}
		o = truncate(o, w-2-rowChrome)
		cursor, label := "  ", o
		if i == m.filters.cursor {
			cursor, label = theme.Accent.Render("▸ "), theme.Header.Render(o)
		}
		rows[i] = cursor + box + " " + label
	}
	if len(rows) == 0 {
		rows = []string{theme.Label.Render("  no match")}
	}
	_, h := m.size()
	lead := 2 // the footer and the query line
	rows = windowAround(rows, max(h-9-lead, 3), m.filters.cursor)
	title := filterLabels[field]
	if len(visible) > len(rows) {
		title += fmt.Sprintf(" %d/%d", m.filters.cursor+1, len(visible))
	}
	body := strings.Join(rows, "\n")
	body = truncate(m.filters.search.line(), w-2) + "\n" + body
	return modalPanel(title, body, footer, w, theme.BorderFocus)
}
