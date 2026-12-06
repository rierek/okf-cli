package envelope

import (
	"os"
	"strings"
	"testing"
)

// capture runs f with stdout redirected and returns what it printed.
func capture(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()
	f()
	w.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			return sb.String()
		}
	}
}

func TestNextTextMode(t *testing.T) {
	if got := capture(t, func() { Next("okf check") }); got != "Next: okf check\n" {
		t.Errorf("Next = %q", got)
	}
}

func TestNextInEnvelope(t *testing.T) {
	got := capture(t, func() {
		Run("list", func() (any, error) { Next("first"); Next("okf read <path>"); return 1, nil })
	})
	want := `{"command": "list", "ok": true, "data": 1, "warnings": [], "next": "okf read <path>", "error": null}` + "\n"
	if got != want {
		t.Errorf("envelope = %q, want %q", got, want)
	}
	got = capture(t, func() { Run("list", func() (any, error) { return 1, nil }) })
	if !strings.Contains(got, `"next": null`) {
		t.Errorf("no next step must give null: %q", got)
	}
	// the step does not leak into the next call, and the text path is back after Run
	if got := capture(t, func() { Next("x") }); got != "Next: x\n" {
		t.Errorf("Next after Run = %q", got)
	}
}
