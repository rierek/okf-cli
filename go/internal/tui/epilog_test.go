package tui

import (
	"strings"
	"testing"
)

func TestEpilogKeyRowsAreTables(t *testing.T) {
	want := `  [tui]
    Key     Meaning
    editor  editor command; empty: $VISUAL, then $EDITOR, then vi
    theme   latte, frappe, macchiato or mocha (default: mocha)
    accent  #rrggbb; empty: the built-in accent
  [tui.tracker]  where the ` + "`t`" + ` key sends maintenance tasks
`
	if !strings.Contains(tuiEpilog, want) {
		t.Errorf("epilog lacks the aligned key rows:\n%s", tuiEpilog)
	}
	if strings.Contains(tuiEpilog, " \n") {
		t.Errorf("epilog has a line with a trailing space:\n%s", tuiEpilog)
	}
}
