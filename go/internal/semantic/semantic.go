// Package semantic is the semantic arm of find (Python okf.semantic): the concept vectors of the
// tag-vector store, the query embedding, cosine ranking and the tag expansion of --expand-tags,
// plus the `build-semantic-index` command that fills the store. Every read degrades to "arm
// skipped" with one note and never raises; the vectors are written only through the tagvec
// package, the one write path shared with `build-tagvec`.
package semantic

import (
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sync"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/rank"
	"github.com/rierek/okf-cli/go/internal/sqlstore"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/tagvec"
	"github.com/rierek/okf-cli/go/internal/textout"
	"github.com/rierek/okf-cli/go/internal/where"
)

// Register attaches the `build-semantic-index` command.
func Register(app *cli.App) {
	app.Attach("build-semantic-index", cli.Spec{
		Args: []cli.Arg{
			{Flags: []string{"--if-stale"}, Action: cli.StoreTrue,
				Help: "skip the run when semantic_coverage() already reports every on-disk concept embedded " +
					"(default: always fill the delta)"},
			cli.JSON(),
		},
		Handler: build,
	})
}

// queryVectors is Python's _QUERY_VEC_CACHE: one query text is embedded once per process, so
// --expand-tags and the semantic arm share one call. A failure is not cached. The lock guards the
// map only; the embedding call runs outside it, so two searches at once may both embed one text.
var (
	queryVectorsMu sync.Mutex
	queryVectors   = map[string][]float64{}
)

// embedQuery is the embedding call of a query; tests replace it.
var embedQuery = tagvec.EmbedQuery

// queryVector embeds text with the configured endpoint. The cache is keyed by endpoint, model and
// text, so a changed setting never serves a vector of another model.
func queryVector(ep tagvec.Endpoint, text string) ([]float64, error) {
	cacheKey := ep.URL + "\x00" + ep.Model + "\x00" + text
	queryVectorsMu.Lock()
	v, ok := queryVectors[cacheKey]
	queryVectorsMu.Unlock()
	if ok {
		return v, nil
	}
	v, err := embedQuery(ep, text)
	if err != nil {
		return nil, err
	}
	queryVectorsMu.Lock()
	queryVectors[cacheKey] = v
	queryVectorsMu.Unlock()
	return v, nil
}

// raised reports an error that Python raises outside the try of the query embed (tagvec.Exception):
// it ends the command instead of degrading the arm to lexical results.
func raised(err error) bool {
	var exception *tagvec.Exception
	return errors.As(err, &exception)
}

// unpack is struct.unpack('<{dim}f', blob): the little-endian float32 values of a stored vector.
func unpack(dim int64, blob []byte) ([]float32, error) {
	if dim < 0 || int64(len(blob)) != 4*dim {
		return nil, fmt.Errorf("unpack requires a buffer of %d bytes", 4*dim)
	}
	vec := make([]float32, dim)
	for i := range vec {
		vec[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[4*i:]))
	}
	return vec, nil
}

// vectorRow is one row of a vector query, still packed.
type vectorRow struct {
	name string
	dim  int64
	blob []byte
}

// fetchRows runs a `SELECT <name>, dim, vec ...` query against the store file; an error of SQLite
// comes back as it is.
func fetchRows(dbPath, query string, args ...any) ([]vectorRow, error) {
	db, err := sqlstore.Open(dbPath, sqlstore.Read)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	cursor, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer cursor.Close()
	var rows []vectorRow
	for cursor.Next() {
		var r vectorRow
		if err := cursor.Scan(&r.name, &r.dim, &r.blob); err != nil {
			return nil, err
		}
		rows = append(rows, r)
	}
	return rows, cursor.Err()
}

// hasConceptVectors is `SELECT 1 FROM concept_emb WHERE model = ? LIMIT 1`.
func hasConceptVectors(dbPath, model string) (bool, error) {
	db, err := sqlstore.Open(dbPath, sqlstore.Read)
	if err != nil {
		return false, err
	}
	defer db.Close()
	var one int
	err = db.QueryRow("SELECT 1 FROM concept_emb WHERE model = ? LIMIT 1", model).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// loadConceptVectors is Python _load_concept_vectors: the vectors of model of the concepts the
// filter lets through (the SQL part of it; the residual comes back for the caller to apply). found
// is false (Python None) when there is no store, it is unusable, or it holds no vector for the
// model; an empty result with found true means the filter excluded every stored vector.
func loadConceptVectors(dbPath, model string, filters *where.FindFilters) (vecs []rank.PathVec, found bool, residual *where.FindFilters, err error) {
	clause, params, residual := filters.SQLWhere(where.EMBFilterColumns)
	if !catalogue.RealFS.IsFile(dbPath) {
		return nil, false, residual, nil
	}
	args := append([]any{model}, anys(params)...)
	rows, err := fetchRows(dbPath, "SELECT path, dim, vec FROM concept_emb WHERE model = ?"+clause, args...)
	if err == nil && len(rows) == 0 && filters.HasExpression() {
		var have bool
		if have, err = hasConceptVectors(dbPath, model); err == nil && have {
			return []rank.PathVec{}, true, residual, nil
		}
	}
	if err != nil {
		if sqlstore.IsDatabaseError(err) {
			return nil, false, residual, nil
		}
		return nil, false, residual, err
	}
	if len(rows) == 0 {
		return nil, false, residual, nil
	}
	vecs = make([]rank.PathVec, len(rows))
	for i, r := range rows {
		vec, err := unpack(r.dim, r.blob)
		if err != nil {
			return nil, false, residual, err
		}
		vecs[i] = rank.PathVec{Path: r.name, Vec: vec}
	}
	return vecs, true, residual, nil
}

func anys(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// loadTagVectors is Python _load_tag_vectors: the vectors of model of the registered tags, nil
// when there is no store, it is unusable or it holds none.
func loadTagVectors(dbPath, model string) ([]rank.TagVec, error) {
	if !catalogue.RealFS.IsFile(dbPath) {
		return nil, nil
	}
	rows, err := fetchRows(dbPath, "SELECT tag, dim, vec FROM emb WHERE model = ?", model)
	if err != nil {
		if sqlstore.IsDatabaseError(err) {
			return nil, nil
		}
		return nil, err
	}
	vecs := make([]rank.TagVec, len(rows))
	for i, r := range rows {
		vec, err := unpack(r.dim, r.blob)
		if err != nil {
			return nil, err
		}
		vecs[i] = rank.TagVec{Tag: r.name, Vec: vec}
	}
	return vecs, nil
}

// ExpandQueryTags is Python _expand_query_tags: the (up to 3) registered tags whose vector is
// within cosine 0.6 of the query, best first. Silent: no tag vectors or no embedding backend
// gives none.
func ExpandQueryTags(root, query string) ([]string, error) {
	if !catalogue.RealFS.IsFile(sqlstore.TagvecPath(root)) {
		return nil, nil // no store: the settings are not read
	}
	ep, err := tagvec.LoadEndpoint()
	if err != nil {
		return nil, err
	}
	vecs, err := loadTagVectors(sqlstore.TagvecPath(root), ep.Model)
	if err != nil || len(vecs) == 0 {
		return nil, err
	}
	qvec, err := queryVector(ep, query)
	if raised(err) {
		return nil, err
	}
	if err != nil {
		return nil, nil
	}
	return rank.NearestTags(qvec, vecs, 3, 0.6), nil
}

// Ranking is Python semantic_ranking: the concepts closest to the query by cosine, best first,
// at most limit of them after the --where filter, each with its cosine. No vectors or no
// embedding backend skips the arm with one note, sent to note, and gives none.
func Ranking(root, query string, limit int, filters *where.FindFilters, note func(string)) ([]rank.Scored, error) {
	if !catalogue.RealFS.IsFile(sqlstore.TagvecPath(root)) { // no store: the settings are not read
		note("semantic arm skipped (.tagvec cache/concept embeddings absent) — lexical results only")
		return []rank.Scored{}, nil
	}
	ep, err := tagvec.LoadEndpoint()
	if err != nil {
		return nil, err
	}
	vecs, found, residual, err := loadConceptVectors(sqlstore.TagvecPath(root), ep.Model, filters)
	if err != nil {
		return nil, err
	}
	if !found {
		note("semantic arm skipped (.tagvec cache/concept embeddings absent) — lexical results only")
		return []rank.Scored{}, nil
	}
	if len(vecs) == 0 {
		return []rank.Scored{}, nil
	}
	qvec, err := queryVector(ep, query)
	if raised(err) {
		return nil, err
	}
	if err != nil {
		note(fmt.Sprintf("semantic arm skipped (embedding backend unavailable: %v) — lexical results only", err))
		return []rank.Scored{}, nil
	}
	ranked := rank.RankCosine(qvec, vecs)
	if !residual.HasExpression() {
		return rank.Cut(ranked, limit), nil
	}
	out := []rank.Scored{}
	for _, s := range ranked {
		if len(out) >= limit {
			break
		}
		matched, err := residual.Matches(root, s.Path)
		if err != nil {
			return nil, err
		}
		if matched {
			out = append(out, s)
		}
	}
	return out, nil
}

// build is Python cmd_build_semantic_index: embed every concept whose vector of the configured
// model is missing or out of date and store it. It never raises on an unavailable or failing
// backend: a missing key, a failed batch or any error of the build is a note, and the lexical arm
// is unaffected. An invalid [embedding] setting is an error (exit 2).
func build(root string, a *cli.Args) (any, error) {
	dbPath := sqlstore.TagvecPath(root)
	result := pyjson.O("applied", false, "embedded", 0, "path", dbPath)
	ep, err := tagvec.LoadEndpoint()
	if err != nil {
		return nil, err
	}
	if a.Bool("if_stale") {
		cov, ok, err := Coverage(root)
		if err != nil {
			return nil, err
		}
		if ok && cov.Embedded >= cov.Total {
			if !a.JSON {
				stdio.Printf("build-semantic-index: index is current, skipping rebuild -> %s\n", dbPath)
			}
			envelope.Next("okf find <query>")
			return result, nil
		}
	}
	if v := ep.MissingKey(); v != "" {
		envelope.Note("semantic index build skipped (" + v + " not set) -- run again once it is set, " +
			"or set it before the next SessionStart hook run")
		if !a.JSON {
			stdio.Printf("build-semantic-index: embedded 0 concepts -> %s\n", dbPath)
		}
		envelope.Next("set " + v + ", then run okf build-semantic-index")
		return result, nil
	}
	// The retry lines of embed_resilient are stdout in Python; under --json they would break the
	// one-envelope contract, so they go to stderr there.
	progress := stdio.Writer
	if a.JSON {
		progress = os.Stderr
	}
	written, left, err := fill(root, dbPath, ep.Model, func(texts []string) ([][]float32, error) { return tagvec.Embed(ep, texts) }, progress)
	if err != nil {
		envelope.Note(fmt.Sprintf("semantic index build failed (%s) -- lexical arm unaffected", failureText(err)))
		return result, nil
	}
	result.Set("applied", written > 0)
	result.Set("embedded", written)
	if !a.JSON {
		stdio.Printf("build-semantic-index: embedded %s -> %s\n", textout.Plural(written, "concept", "concepts"), dbPath)
	}
	if left > 0 {
		envelope.Note(fmt.Sprintf("semantic index build incomplete -- %s left unembedded after retries; "+
			"rerun to pick up the rest", textout.Plural(left, "concept", "concepts")))
		envelope.Next("okf build-semantic-index")
	} else {
		envelope.Next("okf find <query>")
	}
	return result, nil
}

// fill embeds the concept delta in batches and writes each batch as it arrives, so a failure
// later keeps what is done. It returns the rows written and the planned concepts left unembedded
// when a batch was skipped (0 when none was).
func fill(root, dbPath, model string, embed func([]string) ([][]float32, error), progress io.Writer) (written, left int, err error) {
	delta, err := tagvec.PlanConceptDelta(root, model, dbPath, "", 0)
	if err != nil {
		return 0, 0, err
	}
	incomplete := false
	for _, batch := range tagvec.Batches(delta, tagvec.BatchItems, tagvec.BatchChars) {
		texts := make([]string, len(batch))
		for i, t := range batch {
			texts[i] = t.Text
		}
		vectors, err := tagvec.EmbedResilient(embed, texts, "concepts "+batch[0].Item+"..", progress)
		if err != nil {
			return 0, 0, err
		}
		if vectors == nil {
			incomplete = true
			continue
		}
		rows := make([]tagvec.ConceptRow, 0, len(batch))
		for i, t := range batch {
			if i >= len(vectors) { // zip(): the shorter of the two decides
				break
			}
			rows = append(rows, tagvec.ConceptRow{Key: t.Key, Path: t.Item, Model: model,
				Dim: len(vectors[i]), Vec: tagvec.PackVec(vectors[i])})
		}
		if err := tagvec.WriteConceptRows(dbPath, rows); err != nil {
			return 0, 0, err
		}
		written += len(rows)
	}
	if incomplete {
		left = len(delta) - written
	}
	return written, left, nil
}
