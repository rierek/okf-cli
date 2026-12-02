package move_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

const concept = "---\ntype: Note\n"

func fieldCatalogue(t *testing.T) string {
	return tree(t, true, map[string]string{
		"old/index.md": v02,
		"old/n.md":     concept + "superseded_by: ../cur/b.md\n---\nx\n",
		"old/l.md":     concept + "superseded_by: /old/t.md\n---\nx\n",
		"old/t.md":     concept + "---\nx\n",
		"cur/index.md": v03,
		"cur/a.md":     concept + "superseded_by: /b.md  # newest\n---\nx\n",
		"cur/b.md": concept + "resource: data/t.csv\nsources:\n  - resource: /data/t.csv\n  - resource: some prose here\n  - resource: ~/host.csv\n" +
			"superseded_by: docs/hull.md\n---\n[body](data/t.csv)\n",
		"cur/data/t.csv": "a\n",
	})
}

// An inbound path field keeps its form: rooted stays rooted in the bundle, only its value changes
// (no other byte of the frontmatter, the comment included); relative across bundles; a legacy
// catalogue-form value becomes rooted in the bundle.
func TestRenameRewritesInboundPathFields(t *testing.T) {
	root := fieldCatalogue(t)
	out := rename(t, root, "cur/b.md", "cur/sub/b.md")
	for _, want := range []string{"path-field cur/a.md [superseded_by]   /b.md  ->  /sub/b.md",
		"path-field old/n.md [superseded_by]   ../cur/b.md  ->  ../cur/sub/b.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry-run lacks %q:\n%s", want, out)
		}
	}
	rename(t, root, "cur/b.md", "cur/sub/b.md", "--apply")
	if got := read(t, root, "cur/a.md"); got != concept+"superseded_by: /sub/b.md  # newest\n---\nx\n" {
		t.Errorf("cur/a.md:\n%s", got)
	}
	if got := read(t, root, "old/n.md"); got != concept+"superseded_by: ../cur/sub/b.md\n---\nx\n" {
		t.Errorf("old/n.md:\n%s", got)
	}
	// into another bundle: relative across bundles; a bare value into the bundle of the field
	rename(t, root, "cur/sub/b.md", "old/b.md", "--apply")
	if got := read(t, root, "cur/a.md"); got != concept+"superseded_by: ../old/b.md  # newest\n---\nx\n" {
		t.Errorf("cur/a.md across bundles:\n%s", got)
	}
	if got := read(t, root, "old/n.md"); got != concept+"superseded_by: b.md\n---\nx\n" {
		t.Errorf("old/n.md into its bundle:\n%s", got)
	}
}

func TestRenameRootsLegacyCatalogueFormPathField(t *testing.T) {
	root := fieldCatalogue(t)
	rename(t, root, "old/t.md", "old/sub/t.md", "--apply")
	if got := read(t, root, "old/l.md"); got != concept+"superseded_by: /sub/t.md\n---\nx\n" {
		t.Errorf("old/l.md:\n%s", got)
	}
}

// The moved concept rebases its own path fields; host paths, hull-relative values and prose stay.
func TestRenameRebasesOwnPathFields(t *testing.T) {
	root := fieldCatalogue(t)
	rename(t, root, "cur/b.md", "cur/sub/b.md", "--apply")
	want := concept + "resource: ../data/t.csv\nsources:\n  - resource: /data/t.csv\n  - resource: some prose here\n  - resource: ~/host.csv\n" +
		"superseded_by: docs/hull.md\n---\n[body](../data/t.csv)\n"
	if got := read(t, root, "cur/sub/b.md"); got != want {
		t.Errorf("cur/sub/b.md:\n%s", got)
	}
}

// archive rewrites a field that names the archived concept like a rename.
func TestArchiveRewritesPathFields(t *testing.T) {
	root := fieldCatalogue(t)
	if out, _, err := run(t, root, "archive", "cur/b", "--apply"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := read(t, root, "cur/a.md"); !strings.Contains(got, "superseded_by: ../_archive/cur/b.md  # newest") {
		t.Errorf("cur/a.md:\n%s", got)
	}
	if got := read(t, root, "_archive/cur/b.md"); !strings.Contains(got, "resource: ../../cur/data/t.csv") {
		t.Errorf("archived file:\n%s", got)
	}
}

// The JSON lists each rewrite; a value yamlpatch cannot patch (flow style) refuses the move before any write.
func TestRenamePathFieldJSONAndRefusal(t *testing.T) {
	root := fieldCatalogue(t)
	_, raw, err := run(t, root, "rename", "cur/b.md", "cur/sub/b.md", "--json")
	if err != nil || !strings.Contains(raw, `"path_fields": [{"source": "cur/a.md", "field": "superseded_by", "old": "/b.md", "new": "/sub/b.md"}`) {
		t.Fatalf("%v\n%s", err, raw)
	}
	if err := os.WriteFile(filepath.Join(root, "cur/a.md"), []byte(concept+"sources: [{resource: /b.md}]\n---\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = run(t, root, "rename", "cur/b.md", "cur/sub/b.md", "--apply")
	if f := okferr.As(err); err == nil || !strings.Contains(f.Message, "sources[0].resource") || !strings.Contains(f.Message, "cur/a.md") {
		t.Fatalf("refusal: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "cur/b.md")); err != nil {
		t.Errorf("the file moved: %v", err)
	}
}
