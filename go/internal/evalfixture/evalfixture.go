// Package evalfixture seeds and removes the hidden eval fixtures S1-S4: `_okfeval-` prefixed
// concept files placed into two real bundles of a catalogue, so they compete with its other
// concepts for ranking. Each scenario isolates one retrieval property:
//
//	S1  token in title, one H2 and body, correct bundle (ceiling, sanity)
//	S2  same as S1 in the wrong bundle (location sensitivity)
//	S3  correct bundle, generic title, no tags, token in the body only (field weighting)
//	S4  correct bundle, wrong type and no tags (findable only by body or index walk; the type is set
//	    because a file without type is no concept under spec 0.3)
//
// The file name prefix marks ownership: Teardown removes every file with it in any real bundle,
// so it stays idempotent after a partial seed.
package evalfixture

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
)

const (
	// SeedToken is the rare word the fixtures share and the eval queries search for.
	SeedToken = "zqxeval"
	// Prefix starts the name of every fixture file.
	Prefix = "_okfeval-"
	// CorrectBundle and WrongBundle are pinned by name, not derived from the catalogue order.
	CorrectBundle = "knowledge-management"
	WrongBundle   = "testing-quality"
)

type fixture struct {
	id, bundle, title, typ string
	tags                   []string
	body                   string
}

var fixtures = []fixture{
	{
		id: "s1", bundle: CorrectBundle, title: "Zqxeval Sanity Concept", typ: "Concept", tags: []string{"eval-fixture"},
		body: "## Zqxeval Overview\n\n" +
			"This concept exists purely to validate zqxeval retrieval " +
			"as a sanity ceiling: the token zqxeval sits in the title, " +
			"one heading, and this body paragraph.\n",
	},
	{
		id: "s2", bundle: WrongBundle, title: "Zqxeval Sanity Concept (S2)", typ: "Concept", tags: []string{"eval-fixture"},
		body: "## Zqxeval Overview\n\n" +
			"Same placement as S1 — zqxeval in title, heading, and body " +
			"— but seeded into the wrong bundle on purpose, to isolate " +
			"location-sensitivity: find is location-blind, list --where " +
			"is not.\n",
	},
	{
		id: "s3", bundle: CorrectBundle, title: "Generic Fixture Concept", typ: "Concept",
		body: "## Notes\n\n" +
			"A generic concept with a generic title and no matching " +
			"tags. zqxeval appears only here, in body prose, to isolate " +
			"field-weighting and the keyword-vs-semantic gap.\n",
	},
	{
		id: "s4", bundle: CorrectBundle, title: "Zqxeval Metadata-Gap Concept", typ: "Note",
		body: "## Zqxeval Metadata Gap\n\n" +
			"zqxeval appears in title and body, but the frontmatter type is " +
			"wrong and the tags are missing on purpose, so this concept is findable only " +
			"via index-walk or body search, never via list(type, tag).\n",
	},
}

func (f fixture) render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\ntitle: %q\n", f.title)
	if f.typ != "" {
		fmt.Fprintf(&b, "type: %s\n", f.typ)
	}
	fmt.Fprintf(&b, "tags: [%s]\n", strings.Join(f.tags, ", "))
	fmt.Fprintf(&b, "description: hidden eval fixture (%s) — owned by go/internal/evalfixture, do not curate\n", strings.ToUpper(f.id))
	fmt.Fprintf(&b, "---\n\n# %s\n\n%s", f.title, f.body)
	return b.String()
}

// Seed writes the four fixtures under root and returns their paths. A missing pinned bundle is
// created; a symlink or file of that name is an error. Seed removes leftovers of an earlier run
// first.
func Seed(root string) ([]string, error) {
	for _, b := range []string{CorrectBundle, WrongBundle} {
		dir := filepath.Join(root, b)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("evalfixture: %q under %s is not a real bundle directory", b, root)
		}
	}
	if _, err := Teardown(root); err != nil {
		return nil, err
	}
	var written []string
	for _, f := range fixtures {
		path := filepath.Join(root, f.bundle, Prefix+f.id+".md")
		if err := os.WriteFile(path, []byte(f.render()), 0o644); err != nil {
			return written, err
		}
		written = append(written, path)
	}
	return written, nil
}

// Teardown removes every fixture file under the real bundles of root and returns the removed
// paths. Nothing to remove is not an error. Bundle directories Seed created stay.
func Teardown(root string) ([]string, error) {
	bundles, err := catalogue.TopBundles(root)
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, b := range bundles {
		dir := b.Root
		if info, err := os.Lstat(dir); err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if path != dir && strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(name, Prefix) && strings.HasSuffix(name, ".md") {
				if err := os.Remove(path); err != nil {
					return err
				}
				removed = append(removed, path)
			}
			return nil
		})
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}
