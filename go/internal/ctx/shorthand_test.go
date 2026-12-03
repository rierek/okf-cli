package ctx

import (
	"slices"
	"testing"
)

func TestShorthandSkipsTheValuesOfGlobalOptions(t *testing.T) {
	for _, c := range []struct{ in, want []string }{
		{[]string{"ctx", "git-canon"}, []string{"ctx", "show", "git-canon"}},
		{[]string{"--root", "R", "ctx", "git-canon"}, []string{"--root", "R", "ctx", "show", "git-canon"}},
		{[]string{"--root", "R", "--as-of", "2026-12-01", "ctx", "git-canon"}, []string{"--root", "R", "--as-of", "2026-12-01", "ctx", "show", "git-canon"}},
		{[]string{"--as-of", "2026-12-01", "ctx"}, []string{"--as-of", "2026-12-01", "ctx", "list"}},
		{[]string{"--as-of=2026-12-01", "ctx", "--list"}, []string{"--as-of=2026-12-01", "ctx", "list"}},
		{[]string{"--as-of", "2026-12-01", "ctx", "check"}, []string{"--as-of", "2026-12-01", "ctx", "check"}},
		{[]string{"--as-of", "2026-12-01", "find", "x"}, []string{"--as-of", "2026-12-01", "find", "x"}},
	} {
		if got := Shorthand(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Shorthand(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
