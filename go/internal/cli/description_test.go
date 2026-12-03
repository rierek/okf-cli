package cli_test

import (
	"errors"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
)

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
