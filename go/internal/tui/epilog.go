package tui

import (
	"strings"

	"github.com/rierek/okf-cli/go/internal/textout"
)

// tuiEpilog is the text after the options of `okf tui --help`: where the TUI reads its
// settings, state and environment. Raw keeps the line breaks (argparse RawDescriptionHelpFormatter).
// The key list mirrors Settings and loadTracker; the full page is the docs URL at the end.
var tuiEpilog = "settings ($XDG_CONFIG_HOME/okf/config.toml, default ~/.config/okf/config.toml):\n" +
	"  [tui]\n" +
	epilogTable([]string{"Key", "Meaning"}, [][]string{
		{"editor", "editor command; empty: $VISUAL, then $EDITOR, then vi"},
		{"theme", "latte, frappe, macchiato or mocha (default: mocha)"},
		{"accent", "#rrggbb; empty: the built-in accent"},
	}) +
	"  [tui.tracker]  where the `t` key sends maintenance tasks\n" +
	epilogTable([]string{"Key", "Meaning"}, [][]string{
		{"kind", "\"command\" or \"file\""},
		{"command", "kind command: shell command line, run as `sh -c` (the task variables are below)"},
		{"file", "kind file: absolute path, ~ allowed; an Obsidian Tasks line is appended"},
	}) +
	"    The task arrives in OKF_TASK_TITLE, OKF_TASK_BODY, OKF_TASK_PATH, OKF_TASK_REF and\n" +
	"    OKF_TASK_ROOT (quote them in the command).\n" +
	"\n" +
	"state:\n" +
	"  $XDG_STATE_HOME/okf/tui.json (default ~/.local/state/okf/tui.json)\n" +
	"\n" +
	"environment:\n" +
	epilogTable([]string{"Variable", "Use"}, [][]string{
		{"key_env (default VOYAGE_API_KEY)", "the variable [embedding] names in the user config; marks the semantic index as usable (shown by its dot)"},
		{"HERDR_ACTIVE_PANE_ID, HERDR_PANE_ID", "pane for the A hand-off to an agent (herdr)"},
	}) +
	"\n" +
	"Press ? in the TUI for the key help.\n" +
	"Docs: https://rierek.github.io/okf-cli/features/tui/\n"

// epilogTable is textout.Table indented by four spaces, under its section line.
func epilogTable(header []string, rows [][]string) string {
	lines := strings.SplitAfter(textout.Table(header, rows), "\n")
	return "    " + strings.Join(lines[:len(lines)-1], "    ")
}
