package tui

import (
	"os"
	"testing"
)

// TestDemoRoot writes the glossary fixture to $OKFT_DEMO_ROOT for a manual acceptance of the
// glossary view: the own project demo with the term reference Shared, the nested collections Basics
// and Outer, the collection reference Extcol, and the project ext whose term Shared and collection
// Extcol they reach. `just tui-demo-root DIR` runs it; without the variable it skips.
func TestDemoRoot(t *testing.T) {
	dir := os.Getenv("OKFT_DEMO_ROOT")
	if dir == "" {
		t.Skip("set by just tui-demo-root")
	}
	fixtureIn(t, dir, cardsRegister, map[string]string{"ext": extRegister})
}
