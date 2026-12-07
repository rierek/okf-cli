package ctx_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/stdio"
)

// outputRoot is a catalogue with the ctx `s` (one required, one reference entry) and one page that
// links into it from outside the ctx.
func outputRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range map[string]string{
		"own/a.md":  "# A\n\n[gone](gone.md)\n",
		"own/b.md":  "[a](a.md)\n",
		"own/c.md":  "[a](a.md)\n",
		"other.md":  "[a](own/a.md)\n",
		"_ctx/s.md": "---\ntype: Context\ndescription: Two pages\n---\n\n# s\n\n| pos | mode | path | comment |\n|---|---|---|---|\n| 1 | pflicht | [a](../own/a.md) | a |\n| 2 | referenz | [b](../own/b.md) | |\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// outputOf runs one ctx verb and returns its text with the catalogue path shortened to ROOT.
func outputOf(t *testing.T, root string, args ...string) string {
	t.Helper()
	return strings.ReplaceAll(ctxCmd(t, root, args...), root, "ROOT")
}

func TestCtxOutputText(t *testing.T) {
	root := outputRoot(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"list"}, "Slug  Description  Entries  Required\n" +
			"s     Two pages    2        1\n" +
			"ctx list: 1 bundle\nNext: okf ctx show <slug>\n"},
		{[]string{"show", "s"}, "ctx s — Two pages\n\nrequired — read in this order:\n" +
			"  1. ROOT/own/a.md  a  ~6 tok\n     why: a\n" +
			"reference — query when needed:\n  - ROOT/own/b.md  b  ~3 tok\n\n" +
			"ctx show: 2 entries (1 required, 1 reference), ~6 tokens for the required set\n" +
			"Next: okf ctx read s\n"},
		{[]string{"read", "s"}, "===== 1/1 ROOT/own/a.md =====\n# A\n\n[gone](gone.md)\nNext: okf ctx show s\n"},
		{[]string{"inbound", "s"}, "Member    Source    Link\n" +
			"own/a.md  other.md  own/a.md\n" +
			"own/a.md  own/c.md  a.md\n" +
			"ctx inbound: 2 links in 2 members, external sources only\n"},
		{[]string{"outbound", "s"}, "Member    Target       Link     Status\n" +
			"own/a.md  own/gone.md  gone.md  missing\n" +
			"ctx outbound: 1 link in 2 members, external targets only\n"},
		{[]string{"create", "n", "own/c.md"}, "created _ctx/n.md (1 entry)\nNext: okf ctx show n\n"},
		{[]string{"add", "s", "own/c.md"}, "added own/c.md to s (pos 2)\nNext: okf ctx show s\n"},
		{[]string{"move", "s", "own/c.md", "--pos", "1"}, "moved own/c.md in s to pos 1\nNext: okf ctx show s\n"},
		{[]string{"drop", "s", "own/c.md"}, "dropped own/c.md from s\nNext: okf ctx show s\n"},
		{[]string{"remove", "n"}, "removed _ctx/n.md (1 entry)\n"},
	} {
		if got := outputOf(t, root, tc.args...); got != tc.want {
			t.Errorf("ctx %v:\n got: %q\nwant: %q", tc.args, got, tc.want)
		}
	}
}

// remove names the files that still link to the bundle and points at check; list of nothing prints
// its summary and no next step.
func TestCtxOutputRemoveLinkedAndEmptyList(t *testing.T) {
	root := outputRoot(t)
	if err := os.WriteFile(filepath.Join(root, "other.md"), []byte("[s](_ctx/s.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "removed _ctx/s.md (2 entries)\nwarning: 1 file still links to _ctx/s.md:\n  other.md\nNext: okf check\n"
	if got := outputOf(t, root, "remove", "s"); got != want {
		t.Errorf("remove:\n got: %q\nwant: %q", got, want)
	}
	if got := outputOf(t, root, "list"); got != "ctx list: 0 bundles\n" {
		t.Errorf("empty list: %q", got)
	}
}

// rename moves the bundle through the shared move core, which prints no next step of its own: the
// output ends in the ctx rename summary and the one Next line of ctx rename.
func TestCtxOutputRename(t *testing.T) {
	got := outputOf(t, outputRoot(t), "rename", "s", "t")
	if !strings.Contains(got, "\nctx rename: moved 1 concept, ") || !strings.HasSuffix(got, "\nNext: okf ctx show t\n") ||
		strings.Count(got, "Next:") != 1 {
		t.Errorf("rename:\n%s", got)
	}
}

// ctxErr runs one ctx verb and returns the error its handler gives back.
func ctxErr(t *testing.T, root string, args ...string) error {
	t.Helper()
	parsed, err := testApp().Parse(append([]string{"ctx"}, args...))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	saved := stdio.Writer
	stdio.Writer = &bytes.Buffer{}
	t.Cleanup(func() { stdio.Writer = saved })
	_, err = parsed.Handler(root, parsed.Args)
	return err
}

// A dead required entry is a non-conformant result (exit class 4), whichever verb meets it.
func TestCtxDeadEntryExitsFour(t *testing.T) {
	root := outputRoot(t)
	if err := os.Remove(filepath.Join(root, "own/a.md")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"show", "s"}, {"read", "s"}, {"check"}} {
		if err := ctxErr(t, root, args...); err == nil || okferr.As(err).Code() != 4 {
			t.Errorf("ctx %v: error %v, want exit class 4", args, err)
		}
	}
}

// An editor that cannot start, or that the shell syntax rejects, is invalid input (exit class 2).
func TestCtxEditWithBrokenEditorExitsTwo(t *testing.T) {
	t.Setenv("VISUAL", "")
	for _, editor := range []string{"/nonexistent/ed", `"unterminated`} {
		t.Setenv("EDITOR", editor)
		if err := ctxErr(t, outputRoot(t), "edit", "s"); err == nil || okferr.As(err).Code() != 2 {
			t.Errorf("EDITOR=%q: error %v, want exit class 2", editor, err)
		}
	}
}
