package navigation

import (
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/okflink"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/spec"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func indexArgs() []cli.Arg {
	return []cli.Arg{
		{Dest: "bundle", Nargs: cli.Optional, Help: "bundle to print (default: the whole catalogue TOC)"},
		{Flags: []string{"--full"}, Action: cli.StoreTrue,
			Help: "catalogue TOC: print the structured per-bundle block " +
				"(description, concept count, directories, types, tags) " +
				"instead of the default one-line name+description " +
				"listing; with a bundle arg: print the structured " +
				"bundle summary instead of the raw index.md"},
		cli.JSON(),
	}
}

// bundleTopDirs is Python bundle_top_dirs: the immediate subdirectories of a bundle, sorted,
// without hidden directories and assets/.
func bundleTopDirs(bp string) ([]string, error) {
	names, err := catalogue.RealFS.ListDir(bp)
	if err != nil {
		return nil, err
	}
	dirs := []string{}
	for _, n := range names {
		if catalogue.RealFS.IsDir(catalogue.Join(bp, n)) && !strings.HasPrefix(n, ".") && n != "assets" {
			dirs = append(dirs, n)
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

// bundleTypesAndTags is Python bundle_types_and_tags: the sorted types and tags used across a
// bundle's concepts.
func bundleTypesAndTags(bp string) (types, tags []string, err error) {
	typeSet, tagSet := map[string]bool{}, map[string]bool{}
	for _, ap := range catalogue.IterConcepts(bp, true) {
		text, err := catalogue.ReadFile(ap)
		if err != nil {
			return nil, nil, err
		}
		data := frontmatter.Read(text).Data()
		if t := frontmatter.Text(data, "type", ""); t != "" {
			typeSet[t] = true
		}
		for _, tag := range frontmatter.Tags(data) {
			tagSet[tag] = true
		}
	}
	for t := range typeSet {
		types = append(types, t)
	}
	for t := range tagSet {
		tags = append(tags, t)
	}
	sort.Strings(types)
	sort.Strings(tags)
	return types, tags, nil
}

func conceptCount(bp string) int {
	n := 0
	for range catalogue.IterConcepts(bp, true) {
		n++
	}
	return n
}

// topBundles is the bundles of root per the D80 layout: the bundle directories of a catalogue, or the
// root itself as the one bundle of a single-bundle root. Archived bundles are not part of it.
func topBundles(root string) ([]okflink.Bundle, error) {
	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(layout.Bundles(), func(b okflink.Bundle) bool {
		return strings.HasPrefix(b.Name, "_archive/")
	}), nil
}

// findBundle is the bundle called name: one of bundles, else a directory of root that
// catalogue.RequireBundleDir accepts, else that function's error.
func findBundle(root string, bundles []okflink.Bundle, name string) (*okflink.Bundle, error) {
	if i := slices.IndexFunc(bundles, func(b okflink.Bundle) bool { return b.Name == name }); i >= 0 {
		return &bundles[i], nil
	}
	if err := catalogue.RequireBundleDir(root, name); err != nil {
		return nil, err
	}
	return &okflink.Bundle{Name: name, Root: catalogue.Join(root, name)}, nil
}

// renderBundleLine is Python render_bundle_line: name and concept count, prime's compact form.
func renderBundleLine(b okflink.Bundle) string {
	return b.Name + " (" + strconv.Itoa(conceptCount(b.Root)) + " concepts)"
}

// renderBundleBlock is Python render_bundle_block (prime's bundle block).
func renderBundleBlock(b okflink.Bundle, full bool) (string, error) {
	bp := b.Root
	m, err := catalogue.ReadBundleMeta(bp, b.Name)
	if err != nil {
		return "", err
	}
	lines := []string{"bundle: " + b.Name, "description: " + pytext.Collapse(m.Description), "concepts: " + strconv.Itoa(conceptCount(bp))}
	dirs, err := bundleTopDirs(bp)
	if err != nil {
		return "", err
	}
	if len(dirs) > 0 {
		lines = append(lines, "directories:")
		for _, d := range dirs {
			lines = append(lines, "- "+d)
		}
	}
	if full {
		types, tags, err := bundleTypesAndTags(bp)
		if err != nil {
			return "", err
		}
		lines = append(lines, "types: "+strings.Join(types, ", "), "tags: "+strings.Join(tags, ", "))
	}
	return strings.Join(lines, "\n"), nil
}

// bundleSummaryJSON is Python _bundle_summary_json: compact by default, concept count and
// directories only with full.
func bundleSummaryJSON(b okflink.Bundle, full bool) (pyjson.Obj, error) {
	bp := b.Root
	m, err := catalogue.ReadBundleMeta(bp, b.Name)
	if err != nil {
		return nil, err
	}
	summary := pyjson.O("bundle", b.Name, "title", pytext.Collapse(m.Title), "description", pytext.Collapse(m.Description))
	if full {
		dirs, err := bundleTopDirs(bp)
		if err != nil {
			return nil, err
		}
		summary.Set("concepts", conceptCount(bp))
		summary.Set("directories", dirs)
	}
	return summary, nil
}

// conceptsJSON is Python _concepts_json: every concept under bp, sorted by concept id.
func conceptsJSON(bp string) ([]pyjson.Obj, error) {
	now := spec.Utcnow()
	entries := sortedConcepts(bp)
	concepts := make([]pyjson.Obj, 0, len(entries))
	for _, e := range entries {
		meta, fm, err := catalogue.MetaAndFm(e.ap, catalogue.RealFS)
		if err != nil {
			return nil, err
		}
		tier, staleness := spec.TrustFields(fm, now)
		concepts = append(concepts, pyjson.O("id", e.cid, "title", meta.Title, "type", meta.Type,
			"description", meta.Description, "tier", tier, "staleness", staleness))
	}
	return concepts, nil
}

// runIndex is Python cmd_index.
func runIndex(root string, a *cli.Args) (any, error) {
	bundleName, full := a.String("bundle"), a.Bool("full")
	bundles, err := topBundles(root)
	if err != nil {
		return nil, err
	}
	var bundle *okflink.Bundle
	if bundleName != "" {
		if bundle, err = findBundle(root, bundles, bundleName); err != nil {
			return nil, err
		}
	}
	if a.JSON {
		if next := indexNext(bundle, false, len(bundles)); next != "" {
			envelope.Next(next)
		}
		if bundle != nil {
			concepts, err := conceptsJSON(bundle.Root)
			if err != nil {
				return nil, err
			}
			return pyjson.O("bundle", bundle.Name, "concepts", concepts), nil
		}
		summaries := make([]pyjson.Obj, len(bundles))
		for i, b := range bundles {
			if summaries[i], err = bundleSummaryJSON(b, full); err != nil {
				return nil, err
			}
		}
		return pyjson.O("bundles", summaries), nil
	}
	w := newOut()
	if bundle != nil {
		err = printBundle(w, *bundle, full)
	} else {
		err = printCatalogue(w, bundles, full)
	}
	w.Flush()
	if err != nil {
		return nil, err
	}
	if next := indexNext(bundle, full, len(bundles)); next != "" {
		envelope.Next(next)
	}
	return nil, nil
}

// indexNext is the step after `index`: pick a bundle from the catalogue TOC, or read a concept of a
// synthesised bundle listing. A bundle's own index file and the --full block end without one.
func indexNext(bundle *okflink.Bundle, full bool, nBundles int) string {
	if bundle == nil {
		if nBundles > 0 {
			return "okf index <bundle>"
		}
		return ""
	}
	if full || bundleEntryFile(bundle.Root) != "" || conceptCount(bundle.Root) == 0 {
		return ""
	}
	return "okf read <path>"
}

// bundleEntryFile is the bundle's own index file (INDEX-MAP.md, else index.md), "" when it has none.
func bundleEntryFile(bp string) string {
	for _, fn := range []string{"INDEX-MAP.md", "index.md"} {
		if p := catalogue.Join(bp, fn); catalogue.RealFS.IsFile(p) {
			return p
		}
	}
	return ""
}

// printCatalogue prints the catalogue TOC: a Bundle/Description table, or with full one block per
// bundle, then the summary.
func printCatalogue(w io.Writer, bundles []okflink.Bundle, full bool) error {
	if full {
		for _, b := range bundles {
			pairs, err := bundleBlockPairs(b)
			if err != nil {
				return err
			}
			printf(w, "%s\n", textout.Block(pairs))
		}
	} else {
		rows := make([][]string, len(bundles))
		for i, b := range bundles {
			m, err := catalogue.ReadBundleMeta(b.Root, b.Name)
			if err != nil {
				return err
			}
			rows[i] = []string{b.Name, pytext.Collapse(m.Description)}
		}
		printf(w, "%s", textout.Table([]string{"Bundle", "Description"}, rows))
	}
	printf(w, "index: %s\n", textout.Plural(len(bundles), "bundle", "bundles"))
	return nil
}

// bundleBlockPairs is the `index --full` record of one bundle.
func bundleBlockPairs(b okflink.Bundle) ([][2]string, error) {
	m, err := catalogue.ReadBundleMeta(b.Root, b.Name)
	if err != nil {
		return nil, err
	}
	dirs, err := bundleTopDirs(b.Root)
	if err != nil {
		return nil, err
	}
	types, tags, err := bundleTypesAndTags(b.Root)
	if err != nil {
		return nil, err
	}
	pairs := [][2]string{
		{"bundle", b.Name},
		{"description", pytext.Collapse(m.Description)},
		{"concepts", strconv.Itoa(conceptCount(b.Root))},
	}
	if len(dirs) > 0 {
		pairs = append(pairs, [2]string{"directories", strings.Join(dirs, ", ")})
	}
	return append(pairs, [2]string{"types", strings.Join(types, ", ")}, [2]string{"tags", strings.Join(tags, ", ")}), nil
}

// printBundle prints one bundle: the structured block with full, else its own index file verbatim,
// else a listing synthesised from its concepts with a summary.
func printBundle(w io.Writer, b okflink.Bundle, full bool) error {
	if full {
		pairs, err := bundleBlockPairs(b)
		printf(w, "%s", textout.Block(pairs))
		return err
	}
	if p := bundleEntryFile(b.Root); p != "" {
		text, err := catalogue.ReadFile(p)
		printf(w, "%s\n", text)
		return err
	}
	printf(w, "# %s\n\n", b.Name)
	entries := sortedConcepts(b.Root)
	for _, e := range entries {
		meta, err := catalogue.MetaOf(e.ap, catalogue.RealFS)
		if err != nil {
			return err
		}
		desc := ""
		if meta.Description != "" {
			desc = " - " + meta.Description
		}
		printf(w, "* [%s](%s.md) [%s]%s\n", meta.Title, e.cid, meta.Type, desc)
	}
	printf(w, "index: %s\n", textout.Plural(len(entries), "concept", "concepts"))
	return nil
}
