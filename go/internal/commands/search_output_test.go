package commands_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/rierek/okf-cli/go/internal/stdio"
)

// searchText runs `okf <args>` in text mode and returns what the command printed on stdout.
func searchText(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(args)
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	if _, err := parsed.Handler(root, parsed.Args); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
}

func searchWant(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
}

func TestBuildIndexSummaryAndNext(t *testing.T) {
	root := t.TempDir()
	write(t, root, "b/c.md", note+"text\n")
	db := filepath.Join(root, ".fts", "fts.sqlite")
	searchWant(t, searchText(t, root, "build-index"), "build-index: indexed 1 concept -> "+db+"\nNext: okf find <query>\n")
	searchWant(t, searchText(t, root, "build-index", "--if-stale"),
		"build-index: index is current, skipping rebuild -> "+db+"\nNext: okf find <query>\n")
	rc, doc := runEnvelope(t, root, "build-index")
	if rc != 0 || doc["next"] != "okf find <query>" {
		t.Errorf("exit %d, next %v; want 0 and the find step", rc, doc["next"])
	}
}

func TestBuildSemanticIndexSummaryAndNext(t *testing.T) {
	embeddingConfig(t, "[embedding]\nendpoint = \"http://127.0.0.1:1/v1/embeddings\"\nmodel = \"m\"\nkey_env = \"OKF_TEST_EMBED_KEY\"\n")
	t.Setenv("OKF_TEST_EMBED_KEY", "")
	root := t.TempDir()
	write(t, root, "b/c.md", note+"text\n")
	db := filepath.Join(root, ".tagvec", "tag_vectors.sqlite")
	searchWant(t, searchText(t, root, "build-semantic-index"),
		"build-semantic-index: embedded 0 concepts -> "+db+"\nNext: set OKF_TEST_EMBED_KEY, then run okf build-semantic-index\n")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"index":0,"embedding":[0.5,0.5]}]}`))
	}))
	defer srv.Close()
	embeddingConfig(t, "[embedding]\nendpoint = \""+srv.URL+"/v1/embeddings\"\nmodel = \"m\"\n")
	searchWant(t, searchText(t, root, "build-semantic-index"),
		"build-semantic-index: embedded 1 concept -> "+db+"\nNext: okf find <query>\n")
	searchWant(t, searchText(t, root, "build-semantic-index", "--if-stale"),
		"build-semantic-index: index is current, skipping rebuild -> "+db+"\nNext: okf find <query>\n")
}

func TestFindHitsAreBlocksWithSummary(t *testing.T) {
	t.Setenv("VOYAGE_API_KEY", "")
	root := t.TempDir()
	write(t, root, ".okf.toml", "")
	write(t, root, "b/one.md", "---\ntype: Note\ntitle: One\ndescription: first\n---\nzebra\n")
	write(t, root, "b/two.md", "---\ntype: Note\ntitle: Two\ndescription: second\n---\nzebra\n")
	searchWant(t, searchText(t, root, "find", "zebra"), `rank:          1
title:         One
type:          Note
path:          b/one
description:   first
body-snippet:  zebra…
provenance:    lexical

rank:          2
title:         Two
type:          Note
path:          b/two
description:   second
body-snippet:  zebra…
provenance:    lexical
find: 2 hits
`)
	searchWant(t, searchText(t, root, "find", "nomatchatall"), "find: 0 hits\n")
}

func TestFindZeroHitsNextIsTheNearestTags(t *testing.T) {
	t.Setenv("VOYAGE_API_KEY", "")
	root := t.TempDir()
	write(t, root, ".okf.toml", "")
	write(t, root, "b/one.md", "---\ntype: Note\ntags: [deployment]\n---\nzebra\n")
	want := "nearest registered tags: deployment\nfind: 0 hits\nNext: okf find \"deployment\"\n"
	searchWant(t, searchText(t, root, "find", "deploymnt"), want)
	rc, doc := runEnvelope(t, root, "find", "deploymnt")
	if rc != 0 || doc["next"] != `okf find "deployment"` {
		t.Errorf("exit %d, next %v; want 0 and the nearest-tag search", rc, doc["next"])
	}
}
