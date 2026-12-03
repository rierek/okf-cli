package glossarycmd

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"nas/volume1/data/git/okf-tools/go/internal/tui/theme"
)

// The colours are the Catppuccin Mocha tones of theme.StatusTones, the ones the TUI pills use.
var mocha, _ = theme.ByName("mocha")

// painter colours a status for the text answer; a status without a colour stays plain.
type painter func(status string) string

// plain leaves the text as it is: pipe, NO_COLOR, --json.
func plain(status string) string { return status }

// stdoutPainter colours only when stdout is a terminal. CLICOLOR_FORCE does not count: a pipe never
// gets an escape sequence.
func stdoutPainter() painter {
	return profilePainter(termenv.NewOutput(os.Stdout).ColorProfile())
}

// profilePainter paints in the colours of the profile; Ascii has none, and NO_COLOR, set and not
// empty (no-color.org), takes them away in any profile.
func profilePainter(profile termenv.Profile) painter {
	if profile == termenv.Ascii || os.Getenv("NO_COLOR") != "" {
		return plain
	}
	return func(status string) string {
		tone, ok := theme.StatusTones[status]
		if !ok {
			return status
		}
		return termenv.String(status).Foreground(profile.Color(mocha.Hex(tone))).String()
	}
}

// pad fills s with spaces to n cells of display width; padding comes before painting, so colour never
// skews a column.
func pad(s string, n int) string {
	return s + strings.Repeat(" ", max(0, n-lipgloss.Width(s)))
}
