package navigation

import (
	"sort"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/spec"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
	"github.com/rierek/okf-cli/go/internal/where"
)

type listHit struct {
	title, typ, path, desc string
	tier                   string
	staleness              string
}

// runList is Python cmd_list: the complete set a required --where selects, sorted by title.
func runList(root string, a *cli.Args) (any, error) {
	if !a.Has("where") {
		return nil, okferr.New(okferr.InvalidInput, "(error: pass --where, e.g. --where 'type = Runbook')")
	}
	expr := a.String("where")
	filters, err := where.CompileWhere(&expr, false, nil)
	if err != nil {
		return nil, err
	}
	now := filters.Now()
	scopes, err := catalogue.ResolveScopes(root, "", filters.IncludeArchive(), false)
	if err != nil {
		return nil, err
	}
	var hits []listHit
	for _, scope := range scopes {
		for _, ap := range catalogue.IterConcepts(scope.Path, true) {
			meta, fm, err := catalogue.MetaAndFm(ap, catalogue.RealFS)
			if err != nil {
				return nil, err
			}
			path := conceptPath(root, ap)
			if !filters.MatchesLoaded(path, fm) {
				continue
			}
			tier, staleness := spec.TrustFields(fm, now)
			hits = append(hits, listHit{meta.Title, meta.Type, path, meta.Description, tier, staleness})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return pytext.Casefold(hits[i].title) < pytext.Casefold(hits[j].title) })
	if a.JSON {
		out := make([]pyjson.Obj, len(hits))
		for i, h := range hits {
			out[i] = pyjson.O("title", h.title, "type", h.typ, "path", h.path, "description", h.desc,
				"tier", h.tier, "staleness", h.staleness)
		}
		nextRead(len(hits))
		return out, nil
	}
	rows := make([][]string, len(hits))
	for i, h := range hits {
		rows[i] = []string{h.title, h.typ, h.path, pytext.Collapse(h.desc)}
	}
	stdio.Print(textout.Table([]string{"Title", "Type", "Path", "Description"}, rows))
	stdio.Println("list: " + textout.Plural(len(hits), "concept", "concepts"))
	nextRead(len(hits))
	return nil, nil
}

// nextRead is the step after a list of concepts: read one of them. An empty list has no step.
func nextRead(n int) {
	if n > 0 {
		envelope.Next("okf read <path>")
	}
}
