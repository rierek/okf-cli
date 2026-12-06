package find

import (
	"encoding/binary"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/sqlstore"
	"nas/volume1/data/git/okf-tools/go/internal/tagvec"
)

// vec32 packs v as the store does: little-endian float32.
func vec32(v ...float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return b
}

// embeddingCounter serves an OpenAI-compatible /v1/embeddings endpoint, counts its requests, and
// points the user config at it. The URL path is unique per test, so the query-vector cache of the
// semantic package never answers for a request another test made.
func embeddingCounter(t *testing.T, model string) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		fmt.Fprint(w, `{"data":[{"index":0,"embedding":[1,0]}]}`)
	}))
	t.Cleanup(srv.Close)
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	if err := os.MkdirAll(filepath.Join(cfg, "okf"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := fmt.Sprintf("[embedding]\nendpoint = %q\nmodel = %q\n", srv.URL+"/"+t.Name()+"/v1/embeddings", model)
	if err := os.WriteFile(filepath.Join(cfg, "okf", "config.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	return &n
}

// Lexical never calls the embedding endpoint, whichever arm would: the semantic arm (a store with
// concept vectors) and the tag expansion (a store with tag vectors). The same search without the
// flag does call it, so the zero is the flag's doing and not an absent store.
func TestSearchLexicalNeverCallsTheEmbeddingEndpoint(t *testing.T) {
	cases := map[string]struct {
		seed func(t *testing.T, root, dbPath string)
		opts Options
	}{
		"semantic arm": {
			seed: func(t *testing.T, root, dbPath string) {
				all, err := List(root, nil)
				if err != nil || len(all) == 0 {
					t.Fatalf("List = %d hits, err %v", len(all), err)
				}
				rows := make([]tagvec.ConceptRow, len(all))
				for i, h := range all {
					rows[i] = tagvec.ConceptRow{Key: "k" + h.Path, Path: h.Path, Model: "m", Dim: 2, Vec: vec32(1, 0)}
				}
				if err := tagvec.WriteConceptRows(dbPath, rows); err != nil {
					t.Fatal(err)
				}
			},
			opts: Options{Query: "deploy", Limit: 50},
		},
		"tag expansion": {
			seed: func(t *testing.T, root, dbPath string) {
				rows := []tagvec.TagRow{{Key: "k", Tag: "ops", Model: "m", Dim: 2, Vec: vec32(1, 0)}}
				if err := tagvec.WriteTagRows(dbPath, rows); err != nil {
					t.Fatal(err)
				}
			},
			// no lexical match: a confident lexical result skips the expansion
			opts: Options{Query: "zzunmatchedzz", Limit: 50, ExpandTags: true},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			calls := embeddingCounter(t, "m")
			root := fixtureRoot(t)
			c.seed(t, root, sqlstore.TagvecPath(root))

			lexical := c.opts
			lexical.Lexical = true
			r, err := Search(root, lexical)
			if err != nil {
				t.Fatal(err)
			}
			if name == "semantic arm" && len(r.Hits) == 0 {
				t.Fatal("Lexical search found no hit; want the lexical hits")
			}
			if n := calls.Load(); n != 0 {
				t.Fatalf("Lexical search made %d embedding requests, want 0", n)
			}
			if _, err := Search(root, c.opts); err != nil {
				t.Fatal(err)
			}
			if calls.Load() == 0 {
				t.Fatal("the search without Lexical made no embedding request: the seeded store does not reach the endpoint, the zero above proves nothing")
			}
		})
	}
}
