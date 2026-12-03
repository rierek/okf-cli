package ctxfile

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const ctxHead = "---\ntype: Context\ndescription: d\n---\n\n# slug\n\n| pos | mode | path | comment |\n|---|---|---|---|\n"

func paths(entries []CtxEntry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Path)
	}
	return out
}

// Both link forms and a code span read as the same members.
func TestParseCtxPathCells(t *testing.T) {
	text := ctxHead +
		"| 1 | pflicht | [x](/b/x.md) | legacy |\n" +
		"| 2 | pflicht | [x](../b/x.md) | relative |\n" +
		"| - | nachschlag | [n](../b/my%20note.md) | encoded |\n" +
		"| - | nachschlag | [u](../b/gr\u00fc\u00dfe.md) | umlaut |\n" +
		"| - | nachschlag | [l](/b/my%20note.md) | legacy encoded |\n" +
		"| - | nachschlag | [s](../b/sub/../y.md) | cleaned |\n" +
		"| - | nachschlag | [c](other.md) | inside _ctx |\n" +
		"| - | nachschlag | `~/notes/a.md` | code span |\n" +
		"| - | nachschlag | `/abs/z.md` | code span |\n"
	_, entries, problems := ParseCtx(text)
	want := []string{"b/x.md", "b/x.md", "b/my note.md", "b/gr\u00fc\u00dfe.md", "b/my note.md", "b/y.md", "_ctx/other.md", "~/notes/a.md", "/abs/z.md"}
	if len(problems) != 0 || !slices.Equal(paths(entries), want) {
		t.Errorf("problems %v, paths %v; want %v", problems, paths(entries), want)
	}
}

func TestRenderCtxWritesRelativeLinks(t *testing.T) {
	one, two := 1, 2
	entries := []CtxEntry{
		{Pos: &one, Mode: "pflicht", Path: "b/x.md", Comment: "c"},
		{Pos: &two, Mode: "pflicht", Path: "b/my note.md"},
		{Mode: "nachschlag", Path: "b/gr\u00fc\u00dfe (1)&.md"},
		{Mode: "nachschlag", Path: "_ctx/other.md"},
		{Mode: "nachschlag", Path: "~/notes/a.md"},
		{Mode: "nachschlag", Path: "/abs/z.md"},
	}
	text, err := RenderCtx("slug", "d", entries, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"[x](../b/x.md)", "[my note](../b/my%20note.md)", "[gr\u00fc\u00dfe (1)&](../b/gr\u00fc\u00dfe%20%281%29%26.md)",
		"[other](other.md)", "`~/notes/a.md`", "`/abs/z.md`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered ctx lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "](/") {
		t.Errorf("a rooted cell was written:\n%s", text)
	}
	_, back, problems := ParseCtx(text)
	if len(problems) != 0 || !slices.Equal(paths(back), paths(entries)) {
		t.Errorf("round trip: problems %v, paths %v", problems, paths(back))
	}
}

// A legacy file read and written again has relative cells and the same members.
func TestCtxRoundTripOfLegacyFile(t *testing.T) {
	legacy := ctxHead + "| 1 | pflicht | [x](/b/x.md) | one |\n| - | nachschlag | [n](/b/sub/n.md) | two |\n| - | nachschlag | `~/z.md` | three |\n"
	desc, entries, problems := ParseCtx(legacy)
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	text, err := CtxText(Ctx{Slug: "slug", Description: desc, Entries: entries}, &legacy)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "[x](../b/x.md)") || !strings.Contains(text, "[n](../b/sub/n.md)") || strings.Contains(text, "](/") {
		t.Errorf("not rewritten to the relative form:\n%s", text)
	}
	_, again, _ := ParseCtx(text)
	if !slices.Equal(paths(again), paths(entries)) {
		t.Errorf("members changed: %v vs %v", paths(again), paths(entries))
	}
}

// A path reached through a symlinked root that is itself the bundle becomes bundle-relative, with
// no bundle segment: the form every other command resolves under that root.
func TestNormalizeThroughSymlinkedSingleBundleRoot(t *testing.T) {
	real := t.TempDir()
	if err := os.MkdirAll(filepath.Join(real, "metrics"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "metrics", "m.md"), []byte("---\ntype: Metric\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "acme")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	got, ok := CtxNormalizePath(link, filepath.Join(real, "metrics", "m.md"), true)
	if !ok || got != "metrics/m.md" {
		t.Errorf("CtxNormalizePath = %q, %v; want metrics/m.md", got, ok)
	}
}
