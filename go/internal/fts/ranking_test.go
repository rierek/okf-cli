package fts

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rierek/okf-cli/go/internal/sqlstore"
	"github.com/rierek/okf-cli/go/internal/where"
)

// indexed writes the given concepts (path -> file text) under a temp root and builds its index.
func indexed(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files[".okf.toml"] = "" // a catalogue marker: the bundles are the directories, not the root
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := Build(root, false); err != nil {
		t.Fatal(err)
	}
	return root
}

func ranked(t *testing.T, root, query string) []Row {
	t.Helper()
	filters, err := where.CompileWhere(nil, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows, ok, err := Ranking(root, query, 10, filters, nil)
	if err != nil || !ok {
		t.Fatalf("Ranking: ok=%v err=%v", ok, err)
	}
	return rows
}

// Equal BM25 scores order by path, whatever the insertion order was (`ORDER BY r, path`). The
// file in the bundle root is walked, and so inserted, before the one in the subdirectory, yet its
// path sorts after it.
func TestRankingTiesBreakByPath(t *testing.T) {
	// BM25 normalises by the tokens of the whole row, and the deeper path adds one token to the
	// directory column: its body is one word shorter, so both rows are equally long.
	head := "---\ntype: Note\ntitle: Same\n---\n"
	root := indexed(t, map[string]string{"b/z.md": head + "soup of the day\n", "b/a/y.md": head + "soup of the\n"})
	rows := ranked(t, root, "soup")
	if len(rows) != 2 || rows[0].Path != "b/a/y" || rows[1].Path != "b/z" {
		t.Fatalf("rows = %+v, want b/a/y then b/z", rows)
	}
	if rows[0].Score != rows[1].Score || rows[0].Score <= 0 {
		t.Fatalf("scores %v and %v, want equal and positive", rows[0].Score, rows[1].Score)
	}
}

// The same term ranks the title hit before the tag hit before the body hit.
func TestRankingWeightsTitleOverTagsOverBody(t *testing.T) {
	root := indexed(t, map[string]string{
		"b/inbody.md":  "---\ntype: Note\ntitle: Other one\n---\nsoup\n",
		"b/intags.md":  "---\ntype: Note\ntitle: Other two\ntags: [soup]\n---\nplain\n",
		"b/intitle.md": "---\ntype: Note\ntitle: Soup\n---\nplain\n",
	})
	var got []string
	for _, r := range ranked(t, root, "soup") {
		got = append(got, r.Path)
	}
	want := []string{"b/intitle", "b/intags", "b/inbody"}
	if !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

// Each field beside title, tags and body is indexed: a query that occurs only there finds the page.
func TestRankingFindsPageByAliasHeadingDescriptionAndDirectory(t *testing.T) {
	root := indexed(t, map[string]string{
		"b/one.md":              "---\ntype: Note\ntitle: One\naliases: [Klon ist leer, empty clone]\n---\nplain\n",
		"b/two.md":              "---\ntype: Note\ntitle: Two\n---\nplain\n\n## Rhubarb pie\n\ntext\n",
		"b/three.md":            "---\ntype: Note\ntitle: Three\ndescription: Where the quokka lives\n---\nplain\n",
		"b/zoo/animals/four.md": "---\ntype: Note\ntitle: Four\n---\nplain\n",
	})
	for query, want := range map[string]string{
		"klon ist leer": "b/one",
		"rhubarb":       "b/two",
		"quokka":        "b/three",
		"animals":       "b/zoo/animals/four",
	} {
		rows := ranked(t, root, query)
		if len(rows) == 0 || rows[0].Path != want {
			t.Errorf("query %q = %+v, want %s first", query, rows, want)
		}
	}
}

// An alias hit outranks a body hit of the same term.
func TestRankingAliasBeforeBody(t *testing.T) {
	root := indexed(t, map[string]string{
		"b/body.md":  "---\ntype: Note\ntitle: A\n---\nsoup soup soup\n",
		"b/alias.md": "---\ntype: Note\ntitle: B\naliases: [soup]\n---\nplain\n",
	})
	if rows := ranked(t, root, "soup"); len(rows) != 2 || rows[0].Path != "b/alias" {
		t.Fatalf("rows = %+v, want b/alias first", rows)
	}
}

// A query equal to an alias leads by far, though its words alone occur in many pages.
func TestRankingAliasPhraseLeads(t *testing.T) {
	root := indexed(t, map[string]string{
		"b/one.md":   "---\ntype: Note\ntitle: One\naliases: [Klon ist leer]\n---\nplain\n",
		"b/two.md":   "---\ntype: Note\ntitle: Klon\n---\nist leer\n",
		"b/three.md": "---\ntype: Note\ntitle: Leer\naliases: [ist es]\n---\nklon\n",
	})
	rows := ranked(t, root, "Klon ist leer")
	if len(rows) < 2 || rows[0].Path != "b/one" || rows[0].Score < 1.5*rows[1].Score {
		t.Fatalf("rows = %+v, want b/one first with a 1.5x lead", rows)
	}
}

// Of two pages with the same words the reference page is listed before the topic-work page; a
// --where on type leaves the order to the match alone.
func TestRankingReferenceBeforeTopicWork(t *testing.T) {
	page := func(typ string) string { return "---\ntype: " + typ + "\ntitle: Deploy\n---\ndeploy steps\n" }
	root := indexed(t, map[string]string{"b/a-work.md": page("Activity"), "b/z-ref.md": page("Runbook")})
	if rows := ranked(t, root, "deploy"); len(rows) != 2 || rows[0].Path != "b/z-ref" {
		t.Fatalf("rows = %+v, want b/z-ref first", rows)
	}
	expr := "type = Activity or type = Runbook"
	filters, err := where.CompileWhere(&expr, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := Ranking(root, "deploy", 10, filters, nil)
	if err != nil || len(rows) != 2 || rows[0].Path != "b/a-work" {
		t.Fatalf("rows = %+v, err %v, want b/a-work first (tie by path)", rows, err)
	}
}

// setSchema rewrites the schema row of the index of root: a value, or no row for "".
func setSchema(t *testing.T, root, value string) {
	t.Helper()
	db, err := sqlstore.Open(sqlstore.FTSPath(root), sqlstore.Write)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmt, args := "UPDATE fts_meta SET v = ? WHERE k = 'schema'", []any{value}
	if value == "" {
		stmt, args = "DELETE FROM fts_meta WHERE k = 'schema'", nil
	}
	if _, err := db.Exec(stmt, args...); err != nil {
		t.Fatal(err)
	}
}

const oldSchemaPage = "---\ntype: Note\ntitle: One\naliases: [Klon ist leer]\n---\nplain\n"

// An index built for other columns (no schema row, or an older version) is rebuilt by the query,
// not reported unusable.
func TestRankingRebuildsIndexOfOlderSchema(t *testing.T) {
	for name, stored := range map[string]string{"no row": "", "version 1": "1"} {
		t.Run(name, func(t *testing.T) {
			root := indexed(t, map[string]string{"b/one.md": oldSchemaPage})
			setSchema(t, root, stored)
			filters, _ := where.CompileWhere(nil, false, nil)
			var notes []string
			rows, ok, err := Ranking(root, "klon", 10, filters, func(n string) { notes = append(notes, n) })
			if err != nil || !ok || len(rows) != 1 || len(notes) != 1 {
				t.Fatalf("rows=%+v ok=%v err=%v notes=%v, want one row, ok and one note", rows, ok, err, notes)
			}
			if st, err := Status(root); err != nil || st != Current {
				t.Fatalf("Status = %v, %v, want Current", st, err)
			}
		})
	}
}

// The staleness check counts an index of an older schema as stale.
func TestStatusStaleOnOlderSchema(t *testing.T) {
	root := indexed(t, map[string]string{"b/one.md": oldSchemaPage})
	if st, err := Status(root); err != nil || st != Current {
		t.Fatalf("Status = %v, %v, want Current", st, err)
	}
	setSchema(t, root, "1")
	if st, err := Status(root); err != nil || st != Stale {
		t.Fatalf("Status = %v, %v, want Stale", st, err)
	}
}

// matches counts the concepts an FTS5 MATCH expression selects.
func matches(t *testing.T, root, expr string) int {
	t.Helper()
	db, err := sqlstore.Open(sqlstore.FTSPath(root), sqlstore.Read)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM docs WHERE docs MATCH ?", expr).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Every indexed column gets its text (a column without a value in the build fails the build), and a
// phrase does not run across two aliases.
func TestIndexFillsEveryColumnAndSeparatesAliases(t *testing.T) {
	root := indexed(t, map[string]string{
		"b/d/one.md": "---\ntype: Note\ntitle: ttt\naliases: [aaa bbb, ccc ddd]\ndescription: eee\ntags: [fff]\n---\n# hhh\nggg\n",
	})
	for _, col := range sqlstore.FTSColumns {
		word := map[string]string{"title": "ttt", "aliases": "aaa", "directory": "d", "headings": "hhh", "description": "eee", "tags": "fff", "body": "ggg"}[col.Name]
		if matches(t, root, col.Name+": "+word) != 1 {
			t.Errorf("column %s: %q not found", col.Name, word)
		}
	}
	if matches(t, root, `aliases: "aaa bbb"`) != 1 || matches(t, root, `aliases: "bbb ccc"`) != 0 {
		t.Errorf("phrase must match inside one alias and not across two")
	}
	// The separator is no word a query can produce, not even as a prefix of its own.
	filters, _ := where.CompileWhere(nil, false, nil)
	for _, q := range []string{"o", "ok", "okf", "okfaliasbreak"} {
		if rows, ok, err := Ranking(root, q, 10, filters, nil); err != nil || !ok || len(rows) != 0 {
			t.Errorf("Ranking(%q) = %+v ok=%v err=%v, want no rows", q, rows, ok, err)
		}
	}
}

// A term matches as a prefix and is stemmed, and a diacritic folds: `soups` finds `soup`,
// `cafe` finds `Café` (tokenizer porter unicode61 remove_diacritics 2).
func TestRankingStemsAndFolds(t *testing.T) {
	root := indexed(t, map[string]string{
		"b/one.md": "---\ntype: Note\ntitle: One\n---\nsoup\n",
		"b/two.md": "---\ntype: Note\ntitle: Café\n---\nplain\n",
	})
	if rows := ranked(t, root, "soups"); len(rows) != 1 || rows[0].Path != "b/one" {
		t.Fatalf("soups: %+v", rows)
	}
	if rows := ranked(t, root, "cafe"); len(rows) != 1 || rows[0].Path != "b/two" {
		t.Fatalf("cafe: %+v", rows)
	}
}
