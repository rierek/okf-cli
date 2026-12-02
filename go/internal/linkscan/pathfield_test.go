package linkscan

import (
	"path/filepath"
	"slices"
	"testing"
)

const fieldNote = "---\ntype: Note\nsuperseded_by: /b.md\nsources:\n  - resource: dir/s.md\n  - resource: some scope text\n" +
	"  - resource: https://x.org/y\n  - resource: gone.md\n---\n[body](b.md)\n"

// The path fields that resolve to a file are links next to the body links, labelled with their key
// path; a URL, a scope descriptor and a miss are none. The reference matrix carries the label.
func TestFileMdLinksYieldsPathFields(t *testing.T) {
	root := mkCatalogue(t, map[string]string{
		"cur/index.md": "---\nokf_version: \"0.3\"\n---\n",
		"cur/a.md":     fieldNote,
		"cur/b.md":     "---\ntype: Note\n---\nx\n",
		"cur/dir/s.md": "---\ntype: Note\n---\nx\n",
	})
	layout := layoutOf(t, root)
	links, err := FileMdLinks(layout, filepath.Join(root, "cur/a.md"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range links {
		got = append(got, l.Field+"="+l.Raw)
	}
	if want := []string{"=b.md", "superseded_by=/b.md", "sources[0].resource=dir/s.md"}; !slices.Equal(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
	refs, err := BuildRefMatrix(layout, filepath.Join(root, "cur/b.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []Ref{{"cur/a.md", "b.md", ""}, {"cur/a.md", "/b.md", "superseded_by"}}; !slices.Equal(refs, want) {
		t.Errorf("refs = %v, want %v", refs, want)
	}
}
