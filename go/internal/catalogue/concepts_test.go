package catalogue_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
)

func TestIsReserved(t *testing.T) {
	for name, want := range map[string]bool{
		"index.md": true, "log.md": true, "INDEX.md": false, "Log.md": false,
		"readme.md": false, "README.md": false, "index-map.md": false, "a.md": false,
	} {
		if got := catalogue.IsReserved(name); got != want {
			t.Errorf("IsReserved(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestIsConcept(t *testing.T) {
	fm := func(src string) *yaml.Node { return frontmatter.Read(src).Data() }
	for _, tc := range []struct {
		name, text string
		want       bool
	}{
		{"a.md", "---\ntype: Note\n---\n", true},
		{"README.md", "---\ntype: Runbook\n---\n", true},
		{"INDEX.md", "---\ntype: Note\n---\n", true},
		{"index.md", "---\ntype: Note\n---\n", false},
		{"log.md", "---\ntype: Note\n---\n", false},
		{"a.txt", "---\ntype: Note\n---\n", false},
		{"a.md", "no frontmatter\n", false},
		{"a.md", "---\ntitle: x\n---\n", false},
		{"a.md", "---\ntype: 2026\n---\n", false},
		{"a.md", "---\ntype: \"2026\"\n---\n", true},
		{"a.md", "---\ntype: \"  \"\n---\n", false},
		{"a.md", "---\ntype: ''\n---\n", false},
		{"a.md", "---\ntype: [Note]\n---\n", false},
		{"a.md", "---\n- type\n---\n", false},
	} {
		if got := catalogue.IsConcept(tc.name, fm(tc.text)); got != tc.want {
			t.Errorf("IsConcept(%q, %q) = %v, want %v", tc.name, tc.text, got, tc.want)
		}
	}
}

func put(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const note = "---\ntype: Note\n---\n"

func ids(root string, pruneStaging bool) []string {
	var out []string
	for id := range catalogue.IterConcepts(root, pruneStaging) {
		out = append(out, id)
	}
	return out
}

func TestIterConceptsSet(t *testing.T) {
	b := t.TempDir()
	for rel, text := range map[string]string{
		"a.md": note, "README.md": "# no frontmatter\n", "Runbook.md": "---\ntype: Runbook\n---\n",
		"num.md": "---\ntype: 2026\n---\n", "index.md": note, "sub/log.md": note, "sub/b.md": note,
		"_archive/old.md": note, "_inbox/new.md": note, "assets/doc.md": note,
		".hidden/x.md": note, "sub/.dot.md": note, "sub/.git/y.md": note,
	} {
		put(t, b, rel, text)
	}
	if got, want := ids(b, false), []string{"Runbook", "a", "_archive/old", "_inbox/new", "assets/doc", "sub/b"}; !slices.Equal(got, want) {
		t.Errorf("without pruneStaging: %v, want %v", got, want)
	}
	if got, want := ids(b, true), []string{"Runbook", "a", "sub/b"}; !slices.Equal(got, want) {
		t.Errorf("with pruneStaging: %v, want %v", got, want)
	}
}

func TestIterConceptsSymlinks(t *testing.T) {
	outer := t.TempDir()
	b := filepath.Join(outer, "bundle")
	put(t, outer, "outside.md", note)
	put(t, b, "real.md", note)
	for link, target := range map[string]string{
		"in.md": "real.md", "out.md": filepath.Join(outer, "outside.md"), "dangling.md": "none.md",
	} {
		if err := os.Symlink(target, filepath.Join(b, link)); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := ids(b, true), []string{"in", "real"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestInBundle(t *testing.T) {
	outer := t.TempDir()
	b := filepath.Join(outer, "bundle")
	put(t, outer, "outside.md", note)
	put(t, b, "a.md", note)
	put(t, b, "sub/b.md", note)
	put(t, b, ".hidden/c.md", note)
	if err := os.Symlink(filepath.Join(outer, "outside.md"), filepath.Join(b, "out.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.md", filepath.Join(b, "in.md")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		abs  string
		want bool
	}{
		{filepath.Join(b, "a.md"), true},
		{filepath.Join(b, "sub", "b.md"), true},
		{filepath.Join(b, "in.md"), true},
		{filepath.Join(b, "out.md"), false},
		{filepath.Join(b, ".hidden", "c.md"), false},
		{filepath.Join(b, "missing.md"), false},
		{filepath.Join(outer, "outside.md"), false},
		{b, true},
	} {
		if got := catalogue.InBundle(b, tc.abs); got != tc.want {
			t.Errorf("InBundle(%s) = %v, want %v", tc.abs, got, tc.want)
		}
	}
}

func TestListDirConceptsAppliesConceptSet(t *testing.T) {
	d := t.TempDir()
	put(t, d, "a.md", note)
	put(t, d, "README.md", "no frontmatter\n")
	put(t, d, "num.md", "---\ntype: 2026\n---\n")
	put(t, d, "Runbook.md", "---\ntype: Runbook\n---\n")
	put(t, d, ".hid.md", note)
	rows, err := catalogue.ListDirConcepts(d, d, catalogue.RealFS)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.Name)
	}
	if want := []string{"a", "Runbook"}; !slices.Equal(names, want) {
		t.Errorf("rows %v, want %v", names, want)
	}
}

// §3.2 rule 5 holds for every iterator: a symbolic link that leaves the bundle is skipped.
func TestIteratorsSkipLinksOutOfTheBundle(t *testing.T) {
	outer := t.TempDir()
	b := filepath.Join(outer, "bundle")
	put(t, outer, "outside.md", note)
	put(t, b, "real.md", note)
	for link, target := range map[string]string{
		"in.md": "real.md", "out.md": filepath.Join(outer, "outside.md"), "dangling.md": "none.md",
	} {
		if err := os.Symlink(target, filepath.Join(b, link)); err != nil {
			t.Fatal(err)
		}
	}
	var all []string
	for ap := range catalogue.IterAllMd(b, true) {
		all = append(all, filepath.Base(ap))
	}
	if want := []string{"in.md", "real.md"}; !slices.Equal(all, want) {
		t.Errorf("IterAllMd = %v, want %v", all, want)
	}
	rows, err := catalogue.ListDirConcepts(b, b, catalogue.RealFS)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.Name)
	}
	if want := []string{"in", "real"}; !slices.Equal(names, want) {
		t.Errorf("ListDirConcepts = %v, want %v", names, want)
	}
}

// §3.2 as validate.py reads it: a `type` that is an unquoted date is text and makes a concept; a
// number or a YAML 1.1 boolean word does not.
func TestIsConceptTypeKinds(t *testing.T) {
	for _, c := range []struct {
		fm   string
		want bool
	}{
		{"type: Note", true}, {"type: 2026-01-01", true}, {"type: '5'", true},
		{"type: 5", false}, {"type: yes", false}, {"type: true", false}, {"type: ''", false}, {"type: '  '", false},
		{"type: [a]", false}, {"title: x", false},
	} {
		if got := catalogue.IsConcept("a.md", frontmatter.Read("---\n"+c.fm+"\n---\n").Data()); got != c.want {
			t.Errorf("IsConcept(%q) = %v, want %v", c.fm, got, c.want)
		}
	}
}
