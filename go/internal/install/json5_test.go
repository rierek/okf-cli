package install

import (
	"strings"
	"testing"
	"time"
)

// FuzzOpenclawEntry guards that reading openclaw.json ends, whatever the text: an unterminated string
// or comment, deep nesting and mismatched brackets give an answer or an error, never a hang or a panic.
func FuzzOpenclawEntry(f *testing.F) {
	for _, seed := range []string{
		``, `{`, `}`, `{mcp:`, `{mcp: {servers: {okf: {command: "x`, `{mcp: {servers: {okf: {command: 'x}}}}`,
		`{/* never closed`, `{mcp: {servers: {okf: {command: "x", args: ["mcp"` + "\n", `{// comment only`,
		`{mcp: {servers: {okf: {command: "x", args: ["mcp"]}}}}`, `{mcp: {servers: {okf: 1, okf: 2}}}`,
		`{mcp: {servers: {okf: [}}}}`, `{mcp: {servers: {okf: {args: ]}}}}`, `{mcp: {servers: {okf: {command: [,]}}}}`,
		strings.Repeat("{", 5000), strings.Repeat("[", 5000), `{mcp: {servers: {okf: ` + strings.Repeat("{a:", 3000),
		`{a: ` + strings.Repeat("[", 3000) + strings.Repeat("}", 3000),
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			openclawEntry(text)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("openclawEntry did not end within 2s on %q", text)
		}
	})
}
