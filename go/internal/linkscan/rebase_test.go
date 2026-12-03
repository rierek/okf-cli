package linkscan

import (
	"path/filepath"
	"testing"
)

func TestRebaseAndNormalize(t *testing.T) {
	root := mkCatalogue(t, map[string]string{
		"old/index.md":   "---\nokf_version: \"0.2\"\n---\n",
		"old/owner.md":   "x",
		"old/t.md":       "x",
		"old/sub/s.md":   "x",
		"old/my note.md": "x",
		"cur/index.md":   "---\nokf_version: \"0.3\"\n---\n",
		"cur/deep/c.md":  "x",
		"cur/own.md":     "x",
	})
	layout := layoutOf(t, root)
	owner, consumer := filepath.Join(root, "old/owner.md"), filepath.Join(root, "cur/deep/c.md")
	text := "[a](t.md) [b](sub/s.md#x) [c](/old/t.md) [d](<my note.md> \"T\") [e](https://x.org/a.md) [f](#top) ![g](t.md)\n" +
		"`[code](t.md)`\n[h]: t.md\n"
	want := "[a](../../old/t.md) [b](../../old/sub/s.md#x) [c](../../old/t.md) [d](<../../old/my%20note.md> \"T\") " +
		"[e](https://x.org/a.md) [f](#top) ![g](../../old/t.md)\n`[code](t.md)`\n[h]: ../../old/t.md\n"
	if got := Rebase(layout, text, owner, consumer); got != want {
		t.Errorf("Rebase =\n%s\nwant\n%s", got, want)
	}
	// a rooted link stays rooted inside the bundle of the new file
	if got := Rebase(layout, "[o](/old/t.md)", owner, filepath.Join(root, "old/sub/s.md")); got != "[o](/t.md)" {
		t.Errorf("rooted inside the bundle: %s", got)
	}
	// Normalize: every form of one link reads alike, from either file
	norm := Normalize(layout, text, owner)
	if want := "[a](/old/t.md) [b](/old/sub/s.md#x) [c](/old/t.md) [d](</old/my%20note.md> \"T\") [e](https://x.org/a.md) [f](#top) ![g](/old/t.md)\n`[code](t.md)`\n[h]: /old/t.md\n"; norm != want {
		t.Errorf("Normalize =\n%s\nwant\n%s", norm, want)
	}
	if got := Normalize(layout, Rebase(layout, text, owner, consumer), consumer); got != norm {
		t.Errorf("a rebased copy normalizes differently:\n%s", got)
	}
	// a text without links is returned as it is; a legacy copy in a 0.3 bundle keeps its meaning
	if got := Normalize(layout, "no links here", owner); got != "no links here" {
		t.Errorf("Normalize = %q", got)
	}
	if got := Normalize(layout, "[c](/old/t.md)", consumer); got != "[c](/cur/old/t.md)" {
		t.Errorf("rooted link of a 0.3 bundle that misses reads from the bundle root: %s", got)
	}
}

// A relative link that misses has a lexical target and is rebased like one that hits; a rooted miss
// in a legacy bundle is read from the catalogue root.
func TestRebaseMissesAndExternalNormalize(t *testing.T) {
	files := map[string]string{
		"old/index.md":  "---\nokf_version: \"0.2\"\n---\n",
		"old/owner.md":  "x",
		"cur/index.md":  "---\nokf_version: \"0.3\"\n---\n",
		"cur/deep/c.md": "x",
	}
	root := mkCatalogue(t, files)
	layout := layoutOf(t, root)
	owner, consumer := filepath.Join(root, "old/owner.md"), filepath.Join(root, "cur/deep/c.md")
	text := "[a](gone.md#x) [b](/old/gone.md) [c](../../docs/x.md)"
	want := "[a](../../old/gone.md#x) [b](../../old/gone.md) [c](../../../docs/x.md)"
	if got := Rebase(layout, text, owner, consumer); got != want {
		t.Errorf("Rebase =\n%s\nwant\n%s", got, want)
	}
	// a target outside the catalogue normalizes to the same text wherever the catalogue lies
	other := layoutOf(t, mkCatalogue(t, map[string]string{"old/index.md": files["old/index.md"], "old/owner.md": "x"}))
	otherOwner := filepath.Join(other.Root(), "old/owner.md")
	if a, b := Normalize(layout, "[c](../../docs/x.md)", owner), Normalize(other, "[c](../../docs/x.md)", otherOwner); a != b || a != "[c](/../docs/x.md)" {
		t.Errorf("Normalize = %q and %q", a, b)
	}
}
