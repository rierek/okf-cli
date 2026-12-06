// Package find is the `find` command (Python okf.find): hybrid ranked search over the catalogue.
// The lexical arm (BM25 over the FTS5 index, or the substring scan when there is no usable index)
// and the semantic arm (cosine over the concept vectors) both run under one --where filter; a
// conditional handover decides per query which arm owns the ranking. Every degraded arm says so
// with exactly one stderr note and the command still answers.
package find

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/rank"
	"github.com/rierek/okf-cli/go/internal/spec"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

// Register attaches the `find` command.
func Register(app *cli.App) {
	app.Attach("find", cli.Spec{
		Args: []cli.Arg{
			{Dest: "query", Help: "search terms; quote multi-word queries"},
			{Flags: []string{"--include-topics"}, Action: cli.StoreTrue,
				Help: "widen beyond .okf.toml declared bundle to topic folders"},
			{Flags: []string{"--limit"}, Type: cli.Int, Default: 10, Help: "max results to print (default 10)"},
			cli.WhereArg(),
			{Flags: []string{"--breakdown"}, Action: cli.StoreTrue,
				Help: "print per-hit contributing field(s)/term(s); output is byte-identical to today without this flag"},
			{Flags: []string{"--expand-tags"}, Action: cli.StoreTrue,
				Help: "expand the query with semantically near registered tags before lexical scoring; " +
					"measured against the full catalogue and found ineffective for the vocabulary-mismatch " +
					"class it was built for, so it stays off by default (Q05/D17)"},
			cli.JSON(),
		},
		Epilog:  findEpilog,
		Raw:     true,
		Handler: run,
	})
}

// run is Python cmd_find.
func run(root string, a *cli.Args) (any, error) {
	var expression *string
	if a.Has("where") {
		text := a.String("where")
		expression = &text
	}
	filters, err := Compile(root, expression, a.Bool("include_topics"))
	if err != nil {
		return nil, err
	}
	query, limit := a.String("query"), a.Int("limit")
	result, err := search(root, Options{Query: query, Limit: limit, Filters: filters, ExpandTags: a.Bool("expand_tags")}, envelope.Note)
	if err != nil {
		return nil, err
	}
	if result.Empty {
		if a.JSON {
			return pyjson.O("hits", []any{}, "nearest_tags", []any{}), nil
		}
		stdio.Println("find: 0 hits (empty query)")
		return nil, nil
	}
	breakdown := a.Bool("breakdown")
	shown := result.ranked
	if a.JSON {
		records := make([]pyjson.Obj, len(shown))
		for i, h := range shown {
			records[i] = hitRecord(i+1, h, breakdown, result.maxScore, result.now)
		}
		nearest := []string{}
		if result.matched == 0 {
			if nearest, err = zeroHitSuggestions(root, query); err != nil {
				return nil, err
			}
			nextTags(nearest)
		}
		return pyjson.O("hits", records, "nearest_tags", nearest), nil
	}
	if result.matched == 0 {
		near, err := zeroHitSuggestions(root, query)
		if err != nil {
			return nil, err
		}
		if len(near) > 0 {
			stdio.Printf("nearest registered tags: %s\n", strings.Join(near, ", "))
		}
		stdio.Println("find: 0 hits")
		nextTags(near)
		return nil, nil
	}
	for i, h := range shown {
		if i > 0 {
			stdio.Println("")
		}
		printHit(i+1, h, breakdown, result.maxScore)
	}
	stdio.Printf("find: %s\n", textout.Plural(len(shown), "hit", "hits"))
	return nil, nil
}

// nextTags is the next step of an answer without a hit: the search for the nearest registered tags.
func nextTags(near []string) {
	if len(near) > 0 {
		envelope.Next(fmt.Sprintf("okf find \"%s\"", strings.Join(rank.Cut(near, 2), " ")))
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// zeroHitSuggestions is Python _zero_hit_suggestions: the registered tags nearest to the query's
// terms, for an answer without a hit.
func zeroHitSuggestions(root, query string) ([]string, error) {
	counts, err := catalogue.AllTags(root)
	if err != nil {
		return nil, err
	}
	return rank.ZeroHitSuggestions(rank.Tokenize(query), counts.Sorted(), 5), nil
}

// printHit is one hit block of the text answer.
func printHit(n int, h *rank.Hit, breakdown bool, maxScore int) {
	pairs := [][2]string{{"rank", strconv.Itoa(n)}, {"title", h.Title}, {"type", h.Type}}
	if h.SupersededBy != "" {
		pairs = append(pairs, [2]string{"superseded_by", h.SupersededBy})
	}
	pairs = append(pairs, [2]string{"path", h.Path}, [2]string{"description", h.Desc},
		[2]string{"body-snippet", h.Snip}, [2]string{"provenance", provenance(h)})
	if breakdown {
		switch {
		case h.Provenance == "semantic":
			pairs = append(pairs, [2]string{"score", fmt.Sprintf("cosine %.2f", h.Cosine)},
				[2]string{"contrib", fmt.Sprintf("semantic-only (cosine=%.2f, no keyword field match)", h.Cosine)})
		default:
			pairs = append(pairs, [2]string{"score", fmt.Sprintf("%d/%d", h.Score, maxScore)})
			if h.Contrib != nil {
				pairs = append(pairs, [2]string{"contrib", formatContrib(h.Contrib)})
			} else {
				pairs = append(pairs, [2]string{"contrib", "bm25 (fts5 index; field-level breakdown not available)"})
			}
		}
	}
	stdio.Print(textout.Block(pairs))
}

// provenance is the arm that produced a hit; a hit without one is lexical.
func provenance(h *rank.Hit) string {
	if h.Provenance == "" {
		return "lexical"
	}
	return h.Provenance
}

// formatContrib is Python _format_contrib: which field(s) each term hit.
func formatContrib(c *rank.Contrib) string {
	var parts []string
	for _, f := range []struct {
		name  string
		terms []string
	}{{"title", c.Title}, {"tags", c.Tags}, {"body", c.Body}} {
		if len(f.terms) > 0 {
			parts = append(parts, fmt.Sprintf("%s=[%s]", f.name, strings.Join(f.terms, ",")))
		}
	}
	if len(parts) == 0 {
		return "(none)"
	}
	return strings.Join(parts, "; ")
}

// hitRecord is Python _hit_record: one hit as the envelope carries it, with its trust tier and
// staleness at now, and under --breakdown the values of the arm that produced it.
func hitRecord(n int, h *rank.Hit, breakdown bool, maxScore int, now time.Time) pyjson.Obj {
	record := pyjson.O("rank", n, "title", h.Title, "type", h.Type)
	if h.SupersededBy != "" {
		record.Set("superseded_by", h.SupersededBy)
	}
	tier, staleness := spec.TrustFields(h.FM, now)
	record.Set("path", h.Path)
	record.Set("description", h.Desc)
	record.Set("snippet", h.Snip)
	record.Set("provenance", provenance(h))
	record.Set("tier", tier)
	record.Set("staleness", staleness)
	if breakdown {
		if h.Provenance == "semantic" {
			record.Set("breakdown", pyjson.O("cosine", h.Cosine))
		} else {
			var contrib any
			if h.Contrib != nil {
				contrib = pyjson.O("title", h.Contrib.Title, "tags", h.Contrib.Tags, "body", h.Contrib.Body)
			}
			record.Set("breakdown", pyjson.O("score", h.Score, "max_score", maxScore, "contrib", contrib))
		}
	}
	return record
}
