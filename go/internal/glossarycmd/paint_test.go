package glossarycmd

import (
	"testing"

	"github.com/muesli/termenv"
)

// R3: the status is coloured in Catppuccin Mocha truecolor; the Ascii profile (a pipe) leaves it plain.
func TestStatusColour(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	paint := profilePainter(termenv.TrueColor)
	for status, want := range map[string]string{
		"approved": "\x1b[38;2;166;227;161mapproved\x1b[0m",
		"draft":    "\x1b[38;2;250;179;135mdraft\x1b[0m",
		"removed":  "\x1b[38;2;108;112;134mremoved\x1b[0m",
		"other":    "other",
	} {
		if got := paint(status); got != want {
			t.Errorf("paint(%q) = %q, want %q", status, got, want)
		}
	}
	if got := profilePainter(termenv.Ascii)("approved"); got != "approved" {
		t.Errorf("the Ascii profile paints: %q", got)
	}
	t.Setenv("NO_COLOR", "1")
	if got := profilePainter(termenv.TrueColor)("approved"); got != "approved" {
		t.Errorf("NO_COLOR paints on a colour terminal: %q", got)
	}
}
