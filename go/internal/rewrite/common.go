package rewrite

import (
	"fmt"
	"strings"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/diffs"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

// printFixReport is Python _print_fix_report followed by the closing line: every diff text as it
// is, the files that are not valid UTF-8, then tail (the closing lines).
func printFixReport(files []diffs.FileDiff, skipped []string, tail string) {
	var sb strings.Builder
	diffs.PrintFiles(&sb, files)
	for _, rel := range skipped {
		fmt.Fprintf(&sb, "%s%s  (not valid UTF-8)\n", textout.Pad(textout.Stdout()("skipped"), 15), rel)
	}
	sb.WriteString(tail)
	stdio.Print(sb.String())
}

// nextStep is the Next line of a fix command, from the file count of its run: a --check run that
// found files names the run that writes them, a write run names the check; none when nothing changed.
func nextStep(a *cli.Args, dry bool, touched int) {
	switch {
	case touched == 0:
	case dry:
		envelope.Next(a.Rerun("", "--check"))
	default:
		envelope.Next("okf check")
	}
}
