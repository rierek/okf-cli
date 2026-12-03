package cli_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
)

func TestAsOfOption(t *testing.T) {
	app := cli.NewApp()
	for raw, want := range map[string]time.Time{
		"2026-12-01":                time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		"2026-12-01T10:30:00+02:00": time.Date(2026, 12, 1, 8, 30, 0, 0, time.UTC),
	} {
		parsed, err := app.Parse([]string{"--as-of", raw, "list"})
		if err != nil || !parsed.Args.AsOf.Equal(want) {
			t.Errorf("--as-of %s: AsOf = %v, %v; want %v", raw, parsed, err, want)
		}
	}
	parsed, err := app.Parse([]string{"list"})
	if err != nil || !parsed.Args.AsOf.IsZero() {
		t.Errorf("no --as-of: AsOf = %v, %v; want zero", parsed, err)
	}
	for _, bad := range []string{"yesterday", "2026-12-01T10:30:00", "2026-13-01"} {
		_, err := app.Parse([]string{"--as-of", bad, "list"})
		var usage *cli.UsageError
		if !errors.As(err, &usage) || !strings.Contains(usage.Text, "'"+bad+"'") ||
			!strings.Contains(usage.Text, "date-time") || !strings.Contains(usage.Text, "a date") {
			t.Errorf("--as-of %s: err = %v, want a usage error naming the value and both forms", bad, err)
		}
	}
}

func TestHelpListsAsOf(t *testing.T) {
	_, err := cli.NewApp().Parse([]string{"--help"})
	var help *cli.HelpOutput
	if !errors.As(err, &help) {
		t.Fatalf("--help: %v", err)
	}
	text := strings.Join(strings.Fields(help.Text), " ") // the help wraps its lines
	for _, want := range []string{"--as-of INSTANT", "RFC 3339 date-time with an offset", "or a date, e.g. 2026-12-01"} {
		if !strings.Contains(text, want) {
			t.Errorf("--help lacks %q", want)
		}
	}
}

// The top help names spec 0.3 and the root detection order: marker, bundle frontmatter, single bundle.
func TestHelpNamesRootDetection(t *testing.T) {
	_, err := cli.NewApp().Parse([]string{"--help"})
	var help *cli.HelpOutput
	if !errors.As(err, &help) {
		t.Fatalf("--help: %v", err)
	}
	text := strings.Join(strings.Fields(help.Text), " ")
	i := strings.Index(text, "Root detection (OKF spec 0.3)")
	if i < 0 {
		t.Fatalf("--help lacks the root detection paragraph:\n%s", help.Text)
	}
	rest := text[i:]
	marker, front, single := strings.Index(rest, "catalogue marker"), strings.Index(rest, "frontmatter"), strings.Index(rest, "single bundle")
	if marker < 0 || front < marker || single < front {
		t.Errorf("root detection order wrong: %q", rest)
	}
}
