package glossarycmd

import (
	"os"
	"unicode/utf8"

	"github.com/muesli/termenv"
)

// statusColours is the colour of a status in Catppuccin Mocha: green, peach, overlay0.
var statusColours = map[string]string{"approved": "#a6e3a1", "draft": "#fab387", "removed": "#6c7086"}

// painter colours a status for the text answer; a status without a colour stays plain.
type painter func(status string) string

// plain leaves the text as it is: pipe, NO_COLOR, --json.
func plain(status string) string { return status }

// stdoutPainter colours only when stdout is a terminal and NO_COLOR is unset or empty (no-color.org).
// CLICOLOR_FORCE does not count: a pipe never gets an escape sequence.
func stdoutPainter() painter {
	if os.Getenv("NO_COLOR") != "" {
		return plain
	}
	return profilePainter(termenv.NewOutput(os.Stdout).ColorProfile())
}

// profilePainter paints in the colours of the profile; Ascii has none.
func profilePainter(profile termenv.Profile) painter {
	if profile == termenv.Ascii {
		return plain
	}
	return func(status string) string {
		hex, ok := statusColours[status]
		if !ok {
			return status
		}
		return termenv.String(status).Foreground(profile.Color(hex)).String()
	}
}

// pad fills s with spaces to n runes; padding comes before painting, so colour never skews a column.
func pad(s string, n int) string {
	for i := utf8.RuneCountInString(s); i < n; i++ {
		s += " "
	}
	return s
}
