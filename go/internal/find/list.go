package find

import (
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/rank"
	"nas/volume1/data/git/okf-tools/go/internal/where"
)

// List is every concept of root's search scope that filters select (nil: the default scope, as
// Search), sorted by title (casefold, as `okf list`). No query, no index, no network: Provenance
// "list".
func List(root string, filters *where.FindFilters) ([]Hit, error) {
	if filters == nil {
		var err error
		if filters, err = Compile(root, nil, false); err != nil {
			return nil, err
		}
	}
	now := filters.Now()
	hits := []Hit{}
	err := eachConcept(root, filters, func(path, _ string, fm *yaml.Node, body string) error {
		typ, title, desc := frontmatter.Meta(fm, path[strings.LastIndex(path, "/")+1:])
		hits = append(hits, newHit(root, &rank.Hit{
			Path: path, Title: title, Type: typ,
			Desc: desc, Snip: makeSnippet(body, nil),
			Provenance: "list", FM: fm,
			SupersededBy: pytext.Strip(frontmatter.Text(fm, "superseded_by", "")),
		}, now))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(hits, func(i, j int) bool { return pytext.Casefold(hits[i].Title) < pytext.Casefold(hits[j].Title) })
	return hits, nil
}
