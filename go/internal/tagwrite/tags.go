package tagwrite

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/complete"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/tagvec"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func registerTags(app *cli.App) {
	app.Attach("tags", cli.Spec{
		Args: []cli.Arg{
			{Dest: "query", Nargs: cli.ZeroOrMore,
				Help: "candidate tag(s) to fuzzy-search against the tag universe; omit for full audit dump"},
			{Flags: []string{"--limit"}, Type: cli.Int, Default: 8, Help: "max matches per candidate (default 8)"},
			{Flags: []string{"--singletons"}, Action: cli.StoreTrue, Help: "full-dump mode only: show tags used exactly once"},
			{Flags: []string{"--register"}, Action: cli.Append, Nargs: cli.Exactly(2), Metavar: []string{"TAG", "DESCRIPTION"},
				Help: "add a tag to the TAGS.md registry (closed-vocabulary allow-list); " +
					"DESCRIPTION is required, max 150 chars; repeat the option for several tags"},
			{Flags: []string{"--validate"}, Nargs: cli.OneOrMore, Metavar: []string{"TAG"},
				Help: "check tag(s) against TAGS.md; exit 4 if any are unregistered"},
			cli.JSON(),
		},
		Handler: runTags,
	})
	complete.Attach([]string{"tags"}, "validate", complete.Tags)
}

// runTags is Python cmd_tags: registration first, then validation, else the listing or the search.
func runTags(root string, a *cli.Args) (any, error) {
	if entries := a.StringLists("register"); len(entries) > 0 {
		return tagsRegister(root, a, entries)
	}
	if a.Has("validate") {
		return tagsValidate(root, a)
	}
	counts, err := catalogue.AllTags(root)
	if err != nil {
		return nil, err
	}
	w := newOut()
	defer w.Flush()
	if queries := a.Strings("query"); len(queries) > 0 {
		return tagsSearch(w, a, counts, queries)
	}
	rows := counts.Ranked()
	if a.Bool("singletons") {
		single := rows[:0:0]
		for _, r := range rows {
			if r.Count == 1 {
				single = append(single, r)
			}
		}
		rows = single
	}
	if a.JSON {
		list := make([]pyjson.Obj, len(rows))
		for i, r := range rows {
			list[i] = pyjson.O("tag", r.Tag, "count", r.Count)
		}
		return pyjson.O("tags", list), nil
	}
	switch {
	case len(rows) == 0:
		fmt.Fprintln(w, "tags: 0 tags")
	default:
		cells := make([][]string, len(rows))
		for i, r := range rows {
			cells[i] = []string{r.Tag, strconv.Itoa(r.Count)}
		}
		noun := "tag"
		if a.Bool("singletons") {
			noun = "singleton tag"
		}
		fmt.Fprint(w, textout.Table([]string{"Tag", "Count"}, cells))
		fmt.Fprintf(w, "tags: %s\n", textout.Plural(len(rows), noun, noun+"s"))
	}
	return nil, nil
}

// tagsRegister is the --register branch of cmd_tags: registration in TAGS.md, then the best-effort
// embedding of the new tags.
func tagsRegister(root string, a *cli.Args, entries [][]string) (any, error) {
	ep, err := tagvec.LoadEndpoint() // invalid settings end the command before anything is registered
	if err != nil {
		return nil, err
	}
	added, already, err := registerEntries(root, entries)
	var refused *refusal
	if errors.As(err, &refused) {
		return nil, okferr.New(okferr.InvalidInput, "ERROR: "+refused.msg)
	}
	if err != nil {
		return nil, err
	}
	if len(added) > 0 {
		if !a.JSON {
			stdio.Printf("tags: registered %s in TAGS.md: %s\n", textout.Plural(len(added), "new tag", "new tags"), strings.Join(added, ", "))
		}
		autoEmbedNewTags(os.Stderr, root, ep, added)
	}
	if len(already) > 0 && !a.JSON {
		stdio.Printf("tags: already registered: %s\n", strings.Join(already, ", "))
	}
	return pyjson.O("registered", added, "already_registered", already), nil
}

// autoEmbedNewTags is Python auto_embed_new_tags: the best-effort embedding of newly registered
// tags with the configured endpoint and model, scoped to just those (never a full re-embed), so that
// registration and embedding coverage do not drift apart. It never fails: `tags --register` must
// succeed without a reachable endpoint; a failure is one warning on w that names the cause and the
// remedy. Vectors are written only after a successful embedding.
func autoEmbedNewTags(w io.Writer, root string, ep tagvec.Endpoint, tags []string) {
	rows, err := embedNewTags(root, ep, tags)
	if err != nil {
		fmt.Fprintf(w, "warning: auto-embed skipped for %s (%s) \u2014 "+
			"run okf build-tagvec --produce manually later\n", textout.Plural(len(tags), "new tag", "new tags"), err)
		return
	}
	if rows > 0 {
		fmt.Fprintf(w, "auto-embedded %s (%s)\n", textout.Plural(rows, "new tag", "new tags"), ep.Model)
	}
}

// embedNewTags plans the delta of tags against the store, embeds it and writes the rows; it returns
// the number of rows written.
func embedNewTags(root string, ep tagvec.Endpoint, tags []string) (int, error) {
	model := ep.Model
	output := filepath.Join(root, ".tagvec", "tag_vectors.sqlite")
	delta, err := tagvec.PlanDelta(tags, model, output)
	if err != nil || len(delta) == 0 {
		return 0, err
	}
	texts := make([]string, len(delta))
	for i, t := range delta {
		texts[i] = t.Text
	}
	vectors, err := tagvec.Embed(ep, texts)
	if err != nil {
		return 0, err
	}
	rows := make([]tagvec.TagRow, len(delta))
	for i, t := range delta {
		rows[i] = tagvec.TagRow{Key: t.Key, Tag: t.Item, Model: model, Dim: len(vectors[i]), Vec: tagvec.PackVec(vectors[i])}
	}
	if err := tagvec.WriteTagRows(output, rows); err != nil {
		return 0, err
	}
	return len(rows), nil
}

// tagsValidate is the --validate branch of cmd_tags: every tag against the registry; an unknown tag
// ends with non_conformant (exit 4) and the result as data.
func tagsValidate(root string, a *cli.Args) (any, error) {
	known, err := catalogue.LoadTags(root, "")
	if err != nil {
		return nil, err
	}
	if known == nil {
		if !a.JSON {
			stdio.Println("tags: no TAGS.md, closed vocabulary not enabled")
		}
		return pyjson.O("closed_vocabulary", false, "unknown", []string{}), nil
	}
	checked := a.Strings("validate")
	unknown := []string{}
	for _, t := range checked {
		if !known[t] {
			unknown = append(unknown, t)
		}
	}
	if !a.JSON {
		paint := textout.Stdout()
		rows := make([][]string, len(checked))
		for i, t := range checked {
			status := paint("ok")
			if !known[t] {
				status = paint("missing")
			}
			rows[i] = []string{t, status}
		}
		stdio.Print(textout.Table([]string{"Tag", "Status"}, rows))
		stdio.Printf("tags: %s checked, %d unknown\n", textout.Plural(len(checked), "tag", "tags"), len(unknown))
	}
	if len(unknown) > 0 {
		envelope.Next(fmt.Sprintf("okf tags --register %s \"<description>\"", unknown[0]))
	}
	result := pyjson.O("closed_vocabulary", true, "unknown", unknown)
	if len(unknown) > 0 {
		return nil, okferr.WithResult(okferr.NonConformant, "", result)
	}
	return result, nil
}

// tagsSearch is the query branch of cmd_tags: every query fuzzy-searched against the tags in use.
func tagsSearch(w io.Writer, a *cli.Args, counts catalogue.TagCounts, queries []string) (any, error) {
	universe := counts.Sorted()
	limit := a.Int("limit")
	type match struct {
		tag   string
		count int
	}
	type search struct {
		query   string
		matches []match
	}
	searches := make([]search, len(queries))
	for i, q := range queries {
		searches[i].query = q
		for _, tag := range fuzzyMatches(q, universe, limit) {
			searches[i].matches = append(searches[i].matches, match{tag, counts[tag]})
		}
	}
	if a.JSON {
		list := make([]pyjson.Obj, len(searches))
		for i, s := range searches {
			matches := make([]pyjson.Obj, len(s.matches))
			for k, m := range s.matches {
				matches[k] = pyjson.O("tag", m.tag, "count", m.count)
			}
			list[i] = pyjson.O("query", s.query, "matches", matches)
		}
		return pyjson.O("searches", list), nil
	}
	found := 0
	for i, s := range searches {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "searched: %s\n", s.query)
		if len(s.matches) == 0 {
			fmt.Fprintln(w, "no match \u2014 new tag")
			continue
		}
		rows := make([][]string, len(s.matches))
		for k, m := range s.matches {
			rows[k] = []string{m.tag, strconv.Itoa(m.count)}
		}
		fmt.Fprint(w, textout.Table([]string{"Tag", "Count"}, rows))
		found += len(s.matches)
	}
	fmt.Fprintf(w, "tags: %s for %s\n", textout.Plural(found, "match", "matches"), textout.Plural(len(queries), "query", "queries"))
	return nil, nil
}
