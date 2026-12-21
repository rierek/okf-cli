package find

import (
	"math"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/fts"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/rank"
	"github.com/rierek/okf-cli/go/internal/semantic"
	"github.com/rierek/okf-cli/go/internal/textout"
	"github.com/rierek/okf-cli/go/internal/where"
)

// rankLexically is Python _rank_lexically: the lexical arm's hits and the scale their score is
// printed against. The FTS index answers when there is a usable one (BM25, scores relative to the
// best hit, scale 100); otherwise the substring scan does (field-weighted counts, scale 6 per term).
func rankLexically(root, query string, terms []string, limit int, filters *where.FindFilters, note func(string)) ([]*rank.Hit, int, error) {
	rows, ok, err := fts.Ranking(root, query, limit, filters, note)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		hits, err := substringRanking(root, terms, limit, filters)
		return hits, 6 * len(terms), err
	}
	scores := make([]float64, len(rows))
	for i, r := range rows {
		scores[i] = r.Score
	}
	normalised := rank.NormaliseBM25(scores)
	hits := []*rank.Hit{}
	var missing []string
	for i, r := range rows {
		hit, err := hydrate(root, r.Path, terms, normalised[i], "lexical")
		if err != nil {
			return nil, 0, err
		}
		if hit == nil {
			missing = append(missing, r.Path)
			continue
		}
		hits = append(hits, hit)
	}
	noteMissing(note, missing, "okf build-index")
	return hits, 100, nil
}

// noteMissing reports the ranked paths that name no file, once per arm and run: how many and one
// example. A hit that vanished without a word would hide a stale index or one built under another
// path contract.
func noteMissing(note func(string), missing []string, rebuild string) {
	if len(missing) > 0 {
		note("index lists " + textout.Plural(len(missing), "path", "paths") + " that name no file (e.g. " + missing[0] + "); run " + rebuild)
	}
}

// hydrate is Python _hydrate_hit: the hit a ranked path stands for, read from the concept file
// itself. Only the paths that rank are read, which is what makes the FTS arm cheaper than the full
// scan. It is nil when the path names no file (an index or embedding newer than the tree, or built
// under another path contract); the caller reports those with noteMissing.
func hydrate(root, path string, terms []string, score int, provenance string) (*rank.Hit, error) {
	ap := catalogue.Join(root, path+".md")
	if !catalogue.RealFS.IsFile(ap) {
		return nil, nil
	}
	text, err := catalogue.ReadFile(ap)
	if err != nil {
		return nil, err
	}
	doc := frontmatter.Read(text)
	fm := doc.Data()
	typ, title, desc := frontmatter.Meta(fm, path[strings.LastIndex(path, "/")+1:])
	return &rank.Hit{
		Score: score, Path: path, Title: title, Type: typ, Desc: desc,
		Snip: makeSnippet(doc.Body, terms), Provenance: provenance, FM: fm,
		SupersededBy: pytext.Strip(frontmatter.Text(fm, "superseded_by", "")),
	}, nil
}

// semanticHitList is Python _semantic_hit_dicts: the semantic arm's ranking hydrated into the shape
// of the lexical hits. The score is round(100 * cosine), on the same 0..100 scale as the BM25 score;
// the two are never fused by score (see rank.FuseConditional).
func semanticHitList(root, query string, limit int, filters *where.FindFilters, note func(string)) ([]*rank.Hit, error) {
	terms := rank.Tokenize(query)
	ranked, err := semantic.Ranking(root, query, limit, filters, note)
	if err != nil {
		return nil, err
	}
	hits := []*rank.Hit{}
	var missing []string
	for _, s := range ranked {
		hit, err := hydrate(root, s.Path, terms, int(math.RoundToEven(100*s.Cosine)), "semantic")
		if err != nil {
			return nil, err
		}
		if hit == nil {
			missing = append(missing, s.Path)
			continue
		}
		hit.Cosine = s.Cosine
		hits = append(hits, hit)
	}
	noteMissing(note, missing, "okf build-semantic-index")
	return hits, nil
}

// substringRanking is Python _substring_ranking, the pre-FTS lexical arm and the degradation
// target for a missing or unusable index: substring matching with field weights title 3, tags 2,
// body 1 over a full scan. A topic-work page sorts as if its score were scaled by
// rank.TopicWorkFactor, unless the expression names `type`. The expression is enforced twice on
// purpose: ResolveScopes confines the traversal (the active catalogue, plus the archive when the
// expression names `archived`) and MatchesLoaded re-checks the assembled path against the whole
// expression.
func substringRanking(root string, terms []string, limit int, filters *where.FindFilters) ([]*rank.Hit, error) {
	var hits []*rank.Hit
	err := eachConcept(root, filters, func(path, cid string, fm *yaml.Node, body string) error {
		title := frontmatter.Text(fm, "title", cid)
		score, contrib := rank.ScoreSubstring(title, strings.Join(frontmatter.Tags(fm), " "), body, terms)
		if score == 0 {
			return nil
		}
		hits = append(hits, &rank.Hit{
			Score: score, Path: path, Title: title, Type: frontmatter.Text(fm, "type", ""),
			Desc: frontmatter.Text(fm, "description", ""), Snip: makeSnippet(body, terms),
			Contrib: &contrib, Provenance: "lexical", FM: fm,
			SupersededBy: pytext.Strip(frontmatter.Text(fm, "superseded_by", "")),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rank.OrderSubstring(hits, limit, !filters.MentionsType()), nil
}

// eachConcept calls fn for every concept of root's search scope that filters select: its path
// (as a hit carries it), concept id within its bundle, frontmatter and body.
func eachConcept(root string, filters *where.FindFilters, fn func(path, cid string, fm *yaml.Node, body string) error) error {
	scopes, err := catalogue.ResolveScopes(root, "", filters.IncludeArchive(), !filters.IncludeTopics())
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		rel, err := filepath.Rel(root, scope.Path)
		if err != nil {
			return err
		}
		// The prefix is the bundle's position under root (`_archive/<b>` for an archived one, none
		// for a root that is itself the bundle), so a hit's path is one `okf read` resolves.
		prefix := ""
		if rel != "." {
			prefix = filepath.ToSlash(rel) + "/"
		}
		for cid, ap := range catalogue.IterConcepts(scope.Path, true) {
			text, err := catalogue.ReadFile(ap)
			if err != nil {
				return err
			}
			doc := frontmatter.Read(text)
			fm, body := doc.Data(), doc.Body
			path := prefix + cid
			if !filters.MatchesLoaded(path, fm) {
				continue
			}
			if err := fn(path, cid, fm, body); err != nil {
				return err
			}
		}
	}
	return nil
}
