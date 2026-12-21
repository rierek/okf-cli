// Package fts is the lexical arm of find: the FTS5 index at <root>/.fts/fts.sqlite (its build, its
// staleness check, the topics flag it records), the BM25 query over it and the `build-index`
// command (Python okf.fts). The columns, their weights and the schema version are in sqlstore.
package fts

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/sqlstore"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

// archiveDir is the directory of archived concepts under the root.
const archiveDir = "_archive"

// Register attaches the `build-index` command.
func Register(app *cli.App) {
	app.Attach("build-index", cli.Spec{
		Args: []cli.Arg{
			{Flags: []string{"--include-topics"}, Action: cli.StoreTrue,
				Help: "widen beyond .okf.toml declared bundle to topic folders"},
			{Flags: []string{"--if-stale"}, Action: cli.StoreTrue,
				Help: "skip the rebuild when the existing index is already current (default: always rebuild)"},
			cli.JSON(),
		},
		Handler: run,
	})
}

// run is Python cmd_build_index.
func run(root string, a *cli.Args) (any, error) {
	includeTopics := a.Bool("include_topics")
	if a.Bool("if_stale") {
		dbPath := sqlstore.FTSPath(root)
		if catalogue.RealFS.IsFile(dbPath) {
			stale, err := staleAt(root, dbPath, includeTopics)
			if err != nil {
				return nil, err
			}
			if !stale {
				if a.JSON {
					envelope.Next("okf find <query>")
					return pyjson.O("applied", false, "concepts", nil, "path", dbPath), nil
				}
				stdio.Printf("build-index: index is current, skipping rebuild -> %s\n", dbPath)
				envelope.Next("okf find <query>")
				return nil, nil
			}
		}
	}
	n, dbPath, err := Build(root, includeTopics)
	if err != nil {
		return nil, err
	}
	if a.JSON {
		envelope.Next("okf find <query>")
		return pyjson.O("applied", true, "concepts", n, "path", dbPath), nil
	}
	stdio.Printf("build-index: indexed %s -> %s\n", textout.Plural(n, "concept", "concepts"), dbPath)
	envelope.Next("okf find <query>")
	return nil, nil
}

// concept is one concept of the indexed corpus: its identity in the index (`<bundle>/<id>`, with
// `_archive/` in front for an archived one), its id inside the bundle and its file.
type concept struct {
	path, cid, abs string
	archived       bool
}

// walkCorpus visits every concept the index covers, the active bundles first and then the archive,
// in walk order: the order Python build_fts_index inserts and _fts_index_stale counts. Bundles come
// from ListSearchBundles, so a `.okf.toml` bundle key narrows the corpus unless includeTopics.
func walkCorpus(root string, includeTopics bool, visit func(concept) error) error {
	bundles, err := catalogue.ListSearchBundles(root, includeTopics)
	if err != nil {
		return err
	}
	for _, b := range bundles {
		prefix := catalogue.IDPrefix(root, b)
		for cid, ap := range catalogue.IterConcepts(b.Root, true) {
			if err := visit(concept{path: prefix + cid, cid: cid, abs: ap}); err != nil {
				return err
			}
		}
	}
	archiveRoot := catalogue.Join(root, archiveDir)
	if !catalogue.RealFS.IsDir(archiveRoot) {
		return nil
	}
	archived, err := catalogue.ListArchivedSearch(root, includeTopics)
	if err != nil {
		return err
	}
	for _, b := range archived {
		for cid, ap := range catalogue.IterConcepts(b.Root, true) {
			if err := visit(concept{path: archiveDir + "/" + b.Name + "/" + cid, cid: cid, abs: ap, archived: true}); err != nil {
				return err
			}
		}
	}
	return nil
}

// mtime is Python os.path.getmtime: st_mtime as CPython builds it from the stat result,
// `sec + 1e-9 * nsec` in double arithmetic.
func mtime(path string) (float64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	t := info.ModTime()
	return float64(t.Unix()) + float64(1e-9*float64(t.Nanosecond())), nil
}

// buildSeq numbers the temp files of this process; with the process id it makes the name unique
// for every Build running at the same time.
var buildSeq atomic.Uint64

// Build is Python build_fts_index: it indexes the corpus into a `.tmp` sibling of the index file
// named for this process and call, and replaces the index with it, so a reader never sees a
// half-written index and builds started together (several finds on an old index) never share a file. It returns the
// number of indexed concepts (active and archived) and the index path.
func Build(root string, includeTopics bool) (int, string, error) {
	dbPath := sqlstore.FTSPath(root)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o777); err != nil {
		return 0, "", err
	}
	tmp := fmt.Sprintf("%s.%d.%d.tmp", dbPath, os.Getpid(), buildSeq.Add(1))
	// A crashed process with the same pid and a reused counter left a file of this name: SQLite
	// would open it and fail on its old tables.
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, "", err
	}
	db, err := sqlstore.Open(tmp, sqlstore.Write)
	if err != nil {
		_ = os.Remove(tmp)
		return 0, "", err
	}
	n, err := fill(db, root, includeTopics)
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return 0, "", err
	}
	if err := os.Rename(tmp, dbPath); err != nil {
		_ = os.Remove(tmp)
		return 0, "", err
	}
	return n, dbPath, nil
}

// insertSQL is the insert of one concept into `docs`: path, ctype, then FTSColumns in order.
func insertSQL() string {
	names, marks := "path, ctype", "?, ?"
	for _, col := range sqlstore.FTSColumns {
		names += ", " + col.Name
		marks += ", ?"
	}
	return "INSERT INTO docs(" + names + ") VALUES (" + marks + ")"
}

// aliasBreak separates the aliases of one page in the index. A private-use character is a token of
// its own for the FTS5 tokenizer (unicode61 counts it as a token character), so a phrase cannot
// match across two aliases, and rank.Tokenize (letters and numbers only) never produces it, so no
// query term, not even as a prefix, matches it.
const aliasBreak = "\ue000"

// directory is the folder part of an index path (`bundle/dir/concept`): the bundle and the
// directories above the concept, as words.
func directory(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return ""
	}
	return strings.ReplaceAll(p[:i], "/", " ")
}

// headings is the text of the ATX headings of a body, one per line.
func headings(body string) string {
	var out []string
	for _, h := range catalogue.IterHeadings(body) {
		out = append(out, h.Text)
	}
	return strings.Join(out, "\n")
}

// fill creates the tables, inserts the corpus and the four fts_meta rows in one transaction.
func fill(db *sql.DB, root string, includeTopics bool) (int, error) {
	if _, err := db.Exec(sqlstore.FTSSchema()); err != nil {
		return 0, err
	}
	if _, err := db.Exec(sqlstore.FTSMetaSchema); err != nil {
		return 0, err
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	insert, err := tx.Prepare(insertSQL())
	if err != nil {
		return 0, err
	}
	defer insert.Close()
	var nActive, nArchived int
	newest := 0.0
	err = walkCorpus(root, includeTopics, func(c concept) error {
		text, err := catalogue.ReadFile(c.abs)
		if err != nil {
			return err
		}
		doc := frontmatter.Read(text)
		fm := doc.Data()
		title := frontmatter.Text(fm, "title", "")
		if title == "" {
			title = c.cid
		}
		fields := map[string]string{
			"title": title,
			// The spaces around aliasBreak are load-bearing: unicode61 counts it as a token character,
			// so without them "a\ue000b" is one token and a phrase could match across two aliases.
			"aliases":     strings.Join(frontmatter.Aliases(fm), " "+aliasBreak+" "),
			"directory":   directory(c.path),
			"headings":    headings(doc.Body),
			"description": frontmatter.Text(fm, "description", ""),
			"tags":        strings.Join(frontmatter.Tags(fm), " "),
			"body":        doc.Body,
		}
		args := []any{c.path, frontmatter.Text(fm, "type", "")}
		for _, col := range sqlstore.FTSColumns {
			text, known := fields[col.Name]
			if !known {
				return fmt.Errorf("fts: no value for indexed column %q", col.Name)
			}
			args = append(args, text)
		}
		if _, err := insert.Exec(args...); err != nil {
			return err
		}
		if c.archived {
			nArchived++
		} else {
			nActive++
		}
		mt, err := mtime(c.abs)
		if err != nil {
			return err
		}
		if mt > newest {
			newest = mt
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	topics := "0"
	if includeTopics {
		topics = "1"
	}
	meta := [][2]string{
		{"n_concepts", strconv.Itoa(nActive)},
		{"n_archived", strconv.Itoa(nArchived)},
		{"newest_mtime", pytext.ReprFloat(newest)},
		{"includes_topics", topics},
		{"schema", sqlstore.FTSSchemaVersion},
	}
	for _, kv := range meta {
		if _, err := tx.Exec("INSERT OR REPLACE INTO fts_meta(k, v) VALUES (?, ?)", kv[0], kv[1]); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return nActive + nArchived, nil
}

// meta is what fts_meta says the index was built from.
type meta struct {
	nActive, nArchived int
	newest             float64
	storedTopics       bool
	schema             string // "" when the index has no `schema` row: built before the version existed
}

// readMeta is the first half of Python _fts_index_stale: ok is false when the rows are
// unreadable, missing or malformed, which counts as stale.
func readMeta(db *sql.DB) (m meta, ok bool) {
	rows, err := db.Query("SELECT k, v FROM fts_meta")
	if err != nil {
		return m, false
	}
	defer rows.Close()
	vals := map[string]sql.NullString{}
	for rows.Next() {
		var k, v sql.NullString
		if err := rows.Scan(&k, &v); err != nil {
			return m, false
		}
		vals[k.String] = v
	}
	if rows.Err() != nil {
		return m, false
	}
	text := func(key string) (string, bool) {
		v, found := vals[key]
		return pytext.Strip(v.String), found && v.Valid
	}
	count := func(key string) (int, bool) {
		s, ok := text(key)
		if !ok {
			return 0, false
		}
		n, err := strconv.Atoi(s)
		return n, err == nil
	}
	if m.nActive, ok = count("n_concepts"); !ok {
		return m, false
	}
	if m.nArchived, ok = count("n_archived"); !ok {
		return m, false
	}
	s, ok := text("newest_mtime")
	if !ok {
		return m, false
	}
	m.newest, err = strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) { // a range error is inf, as float() reads it
		return m, false
	}
	topics := vals["includes_topics"] // meta.get('includes_topics', '0') == '1'
	m.storedTopics = topics.Valid && topics.String == "1"
	m.schema = vals["schema"].String
	return m, true
}

// indexStale is Python _fts_index_stale: whether the corpus differs from what the index was built
// from (concept counts or a newer file). With checkCorpus the index must also have been built for
// the same corpus as includeTopics asks for; without it the counts follow the stored flag. A
// malformed fts_meta counts as stale; an error of the file system is returned.
func indexStale(root string, db *sql.DB, includeTopics, checkCorpus bool) (bool, error) {
	m, ok := readMeta(db)
	if !ok {
		return true, nil
	}
	if m.schema != sqlstore.FTSSchemaVersion {
		return true, nil
	}
	if checkCorpus && m.storedTopics != includeTopics {
		return true, nil
	}
	counted := includeTopics
	if !checkCorpus {
		counted = m.storedTopics
	}
	var nActive, nArchived int
	newest := 0.0
	err := walkCorpus(root, counted, func(c concept) error {
		if c.archived {
			nArchived++
		} else {
			nActive++
		}
		mt, err := mtime(c.abs)
		if err != nil {
			return err
		}
		if mt > newest {
			newest = mt
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return nActive != m.nActive || nArchived != m.nArchived || newest > m.newest, nil
}

// staleAt is indexStale over the index file at dbPath, opened for this call only.
func staleAt(root, dbPath string, includeTopics bool) (bool, error) {
	db, err := sqlstore.Open(dbPath, sqlstore.Read)
	if err != nil {
		return false, err
	}
	defer db.Close()
	return indexStale(root, db, includeTopics, true)
}

// IncludesTopics is Python _fts_index_includes_topics: whether the index was built with
// --include-topics. known is false when there is no index or it is unusable (Python None); an
// index without the key reads as built without topics.
func IncludesTopics(root string) (topics, known bool) {
	dbPath := sqlstore.FTSPath(root)
	if !catalogue.RealFS.IsFile(dbPath) {
		return false, false
	}
	db, err := sqlstore.Open(dbPath, sqlstore.Read)
	if err != nil {
		return false, false
	}
	defer db.Close()
	var v sql.NullString
	err = db.QueryRow("SELECT v FROM fts_meta WHERE k = 'includes_topics'").Scan(&v)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, true
	case err != nil:
		return false, false
	}
	return v.Valid && v.String == "1", true
}
