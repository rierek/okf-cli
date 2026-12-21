package fts

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/rank"
	"github.com/rierek/okf-cli/go/internal/sqlstore"
	"github.com/rierek/okf-cli/go/internal/where"
)

// Row is one hit of the BM25 query: the concept path and its raw score, positive (Python's
// -bm25(); a better match scores higher).
type Row struct {
	Path  string
	Score float64
}

// Ranking is Python _fts_ranking: the concepts matching any term of query as a prefix, best first
// (BM25 with the column weights of sqlstore.FTSColumns, a query of several terms also matching the
// whole phrase in title or aliases; the score of a topic-work page scaled by rank.TopicWorkFactor
// unless the filter names `type`; ties by path), at most limit of them after the --where filter.
// The filter is pushed into SQL as far as it goes; what it cannot cover is applied to each row
// before the cut to limit.
//
// ok is false when the caller must fall back to the substring scan (Python None): no index file,
// or one SQLite cannot read. Either way exactly one note says so through note (nil: silent). A query
// without a term gives no rows and ok true. A stale index is answered and, when note is set, noted.
func Ranking(root, query string, limit int, filters *where.FindFilters, note func(string)) (rows []Row, ok bool, err error) {
	dbPath := sqlstore.FTSPath(root)
	if !catalogue.RealFS.IsFile(dbPath) {
		if note != nil {
			note("lexical index absent — falling back to substring scan; run `okf build-index` for BM25 ranking")
		}
		return nil, false, nil
	}
	if !refreshOldSchema(root, dbPath, note) {
		return nil, false, nil
	}
	terms := rank.Tokenize(query)
	if len(terms) == 0 {
		return []Row{}, true, nil
	}
	quoted := make([]string, len(terms))
	for i, t := range terms {
		quoted[i] = `"` + strings.ReplaceAll(t, `"`, "") + `"*`
	}
	// bm25 is negative, so scaling by a factor below 1 weakens a topic-work page. A --where on type
	// picks the types itself: no reordering beyond the filter then.
	score := "bm25(docs, " + sqlstore.FTSBM25Weights() + ")"
	var params []any
	if !filters.MentionsType() {
		types := rank.TopicWorkTypes()
		marks := strings.TrimSuffix(strings.Repeat("?, ", len(types)), ", ")
		score += " * CASE WHEN ctype IN (" + marks + ") THEN ? ELSE 1 END"
		for _, t := range types {
			params = append(params, t)
		}
		params = append(params, rank.TopicWorkFactor)
	}
	sql := "SELECT path, " + score + " AS r FROM docs WHERE docs MATCH ?"
	match := strings.Join(quoted, " OR ")
	if len(terms) > 1 {
		// A query that is a title or an alias as a whole phrase scores far above pages that share
		// single words with it, so the lexical arm leads the ranking (rank.Confident).
		match += ` OR {title aliases} : "` + strings.ReplaceAll(strings.Join(terms, " "), `"`, "") + `"`
	}
	params = append(params, match)
	clause, clauseParams, residual := filters.SQLWhere(where.FTSFilterColumns)
	sql += clause
	for _, p := range clauseParams {
		params = append(params, p)
	}
	sql += " ORDER BY r, path"
	pushed := !residual.HasExpression()
	if pushed {
		sql += " LIMIT ?"
		params = append(params, limit)
	}
	rows, err = fetch(root, dbPath, sql, params, limit, residual, filters, note)
	if err != nil {
		if sqlstore.IsDatabaseError(err) {
			if note != nil {
				note("lexical index unusable — falling back to substring scan")
			}
			return nil, false, nil
		}
		return nil, false, err
	}
	return rows, true, nil
}

// refreshOldSchema rebuilds an index built for other columns than the binary queries (no `schema`
// row in fts_meta, or another version), keeping the corpus it was built for, and notes it. It
// returns false when the rebuild failed: the caller falls back to the substring scan. An index it
// cannot read at all is left to the query, which reports it as unusable.
func refreshOldSchema(root, dbPath string, note func(string)) bool {
	db, err := sqlstore.Open(dbPath, sqlstore.Read)
	if err != nil {
		return true
	}
	var version string
	err = db.QueryRow("SELECT v FROM fts_meta WHERE k = 'schema'").Scan(&version)
	db.Close()
	if err == nil && version == sqlstore.FTSSchemaVersion || err != nil && !errors.Is(err, sql.ErrNoRows) {
		return true
	}
	topics, _ := IncludesTopics(root)
	if _, _, err := Build(root, topics); err != nil {
		if note != nil {
			note("lexical index is from an older okf and could not be rebuilt (" + err.Error() + ") — falling back to substring scan")
		}
		return false
	}
	if note != nil {
		note("lexical index was from an older okf — rebuilt")
	}
	return true
}

// fetch runs the query, applies the residual filter and, when note is set, checks the index for
// staleness (after the query: a corrupt index must give only the "unusable" note). An error of
// SQLite comes back as it is.
func fetch(root, dbPath, sql string, params []any, limit int, residual, filters *where.FindFilters, note func(string)) ([]Row, error) {
	db, err := sqlstore.Open(dbPath, sqlstore.Read)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	cursor, err := db.Query(sql, params...)
	if err != nil {
		return nil, err
	}
	defer cursor.Close()
	out := []Row{}
	for cursor.Next() {
		if residual.HasExpression() && len(out) >= limit {
			break
		}
		var path string
		var raw float64
		if err := cursor.Scan(&path, &raw); err != nil {
			return nil, err
		}
		if residual.HasExpression() {
			matched, err := residual.Matches(root, path)
			if err != nil {
				return nil, err
			}
			if !matched {
				continue
			}
		}
		out = append(out, Row{Path: path, Score: -raw})
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	cursor.Close() // the staleness check below reads from the same handle
	if note != nil {
		topicsMissing := false
		if filters.IncludeTopics() {
			topics, known := IncludesTopics(root)
			topicsMissing = known && !topics
		}
		if !topicsMissing {
			stale, err := indexStale(root, db, filters.IncludeTopics(), false)
			if err != nil {
				return nil, err
			}
			if stale {
				note("lexical index is stale (catalogue changed since build) — run `okf build-index`")
			}
		}
	}
	return out, nil
}
