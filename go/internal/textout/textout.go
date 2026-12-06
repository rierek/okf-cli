// Package textout is the shared text rendering of the okf commands: the status colours (Catppuccin
// Mocha, terminal only), padded tables, key/value blocks and plurals. The rules that say when to use
// which are the output guideline, wiki/reference/output-guideline.md.
package textout

import (
	"fmt"
	"maps"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/rierek/okf-cli/go/internal/tui/theme"
)

// The colours are the Catppuccin Mocha tones the TUI cards use.
var mocha, _ = theme.ByName("mocha")

// tones is the tone of each state word the text answer colours: the glossary statuses of the TUI
// plus the severities and plan verbs of the commands. A word not in it stays plain.
var tones = func() map[string]string {
	m := maps.Clone(theme.StatusTones)
	for tone, words := range map[string]string{
		"red":      "error failed refused missing unresolvable",
		"yellow":   "warning stale ambiguous unresolved uncovered outdated",
		"green":    "ok synced resolved current updated written applied",
		"peach":    "would",
		"blue":     "info",
		"overlay0": "skipped",
	} {
		for _, w := range strings.Fields(words) {
			m[w] = tone
		}
	}
	return m
}()

// Painter colours a state word; a word without a tone stays plain.
type Painter func(word string) string

// Plain leaves the text as it is: pipe, NO_COLOR, --json.
func Plain(word string) string { return word }

// Stdout colours only when stdout is a terminal. CLICOLOR_FORCE does not count: a pipe never gets an
// escape sequence.
func Stdout() Painter {
	return ForProfile(termenv.NewOutput(os.Stdout).ColorProfile())
}

// ForProfile paints in the colours of the profile; Ascii has none, and NO_COLOR, set and not empty
// (no-color.org), takes them away in any profile.
func ForProfile(profile termenv.Profile) Painter {
	if profile == termenv.Ascii || os.Getenv("NO_COLOR") != "" {
		return Plain
	}
	return func(word string) string {
		tone, ok := tones[word]
		if !ok {
			return word
		}
		return termenv.String(word).Foreground(profile.Color(mocha.Hex(tone))).String()
	}
}

// Pad fills s with spaces to n cells of display width; padding comes before painting, so colour
// never skews a column.
func Pad(s string, n int) string {
	return s + strings.Repeat(" ", max(0, n-lipgloss.Width(s)))
}

// Plural is "1 concept", "3 concepts": n with the one or the many form of the noun.
func Plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Table lays rows out under header: columns padded to their widest cell (display width, so a painted
// cell does not skew them) and separated by two spaces; the last column is not padded and no line
// ends in a space. No rows give "".
func Table(header []string, rows [][]string) string {
	if len(rows) == 0 {
		return ""
	}
	widths := make([]int, len(header))
	for _, row := range append([][]string{header}, rows...) {
		for i, cell := range row {
			widths[i] = max(widths[i], lipgloss.Width(cell))
		}
	}
	var sb strings.Builder
	for _, row := range append([][]string{header}, rows...) {
		line := make([]string, len(row))
		for i, cell := range row {
			line[i] = Pad(cell, widths[i])
		}
		sb.WriteString(strings.TrimRight(strings.Join(line, "  "), " "))
		sb.WriteByte('\n')
	}
	return sb.String()
}

// Block prints one `key:  value` line per pair; the values start in one column, two spaces after the
// longest `key:`.
func Block(pairs [][2]string) string {
	width := 0
	for _, p := range pairs {
		width = max(width, len(p[0])+1)
	}
	var sb strings.Builder
	for _, p := range pairs {
		sb.WriteString(strings.TrimRight(Pad(p[0]+":", width)+"  "+p[1], " "))
		sb.WriteByte('\n')
	}
	return sb.String()
}
