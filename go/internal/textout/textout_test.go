package textout

import (
	"testing"

	"github.com/muesli/termenv"
)

// R3: the status is coloured in Catppuccin Mocha truecolor; the Ascii profile (a pipe) leaves it plain.
func TestStatusColour(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	paint := ForProfile(termenv.TrueColor)
	for status, want := range map[string]string{
		"approved": "\x1b[38;2;166;227;161mapproved\x1b[0m",
		"draft":    "\x1b[38;2;249;226;175mdraft\x1b[0m",
		"removed":  "\x1b[38;2;108;112;134mremoved\x1b[0m",
		"error":    "\x1b[38;2;243;139;168merror\x1b[0m",
		"would":    "\x1b[38;2;250;179;135mwould\x1b[0m",
		"other":    "other",
	} {
		if got := paint(status); got != want {
			t.Errorf("paint(%q) = %q, want %q", status, got, want)
		}
	}
	if got := ForProfile(termenv.Ascii)("approved"); got != "approved" {
		t.Errorf("the Ascii profile paints: %q", got)
	}
	t.Setenv("NO_COLOR", "1")
	if got := ForProfile(termenv.TrueColor)("approved"); got != "approved" {
		t.Errorf("NO_COLOR paints on a colour terminal: %q", got)
	}
}

func TestPlural(t *testing.T) {
	if got := Plural(1, "concept", "concepts"); got != "1 concept" {
		t.Errorf("one: %q", got)
	}
	if got := Plural(0, "concept", "concepts"); got != "0 concepts" {
		t.Errorf("zero: %q", got)
	}
	if got := Plural(3, "match", "matches"); got != "3 matches" {
		t.Errorf("many: %q", got)
	}
}

// A painted cell is wider in bytes but not in cells: the column must still line up.
func TestTableAlignsPaintedCells(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	paint := ForProfile(termenv.TrueColor)
	got := Table([]string{"Term", "Status"}, [][]string{
		{"a-much-longer-term", paint("approved")},
		{"b", paint("draft")},
	})
	want := "Term                Status\n" +
		"a-much-longer-term  " + paint("approved") + "\n" +
		"b                   " + paint("draft") + "\n"
	if got != want {
		t.Errorf("Table =\n%q\nwant\n%q", got, want)
	}
	if Table([]string{"A"}, nil) != "" {
		t.Error("no rows must give an empty string")
	}
}

func TestTableCutsTrailingSpaces(t *testing.T) {
	got := Table([]string{"A", "B"}, [][]string{{"x", ""}, {"yy", "z"}})
	want := "A   B\nx\nyy  z\n"
	if got != want {
		t.Errorf("Table = %q, want %q", got, want)
	}
}

func TestBlockAlignsValues(t *testing.T) {
	got := Block([][2]string{{"path", "a/b"}, {"type", "Runbook"}, {"description", "d"}})
	want := "path:         a/b\ntype:         Runbook\ndescription:  d\n"
	if got != want {
		t.Errorf("Block = %q, want %q", got, want)
	}
}
