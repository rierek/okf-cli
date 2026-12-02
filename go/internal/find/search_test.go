package find

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"nas/volume1/data/git/okf-tools/go/internal/evalfixture"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/rank"
)

func fixtureRoot(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "catalogue")
	if err := os.CopyFS(dst, os.DirFS(filepath.Join("..", "..", "..", "tests", "catalogue"))); err != nil {
		t.Fatal(err)
	}
	return dst
}

// Warnings belong to one call: a search on a root without indexes emits the same notes every
// time, also when searches run at once, and the notes of one call never show up in another.
func TestSearchWarningsPerCall(t *testing.T) {
	t.Setenv("VOYAGE_API_KEY", "")
	root := fixtureRoot(t)
	first, err := Search(root, Options{Query: "deploy", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Warnings) == 0 {
		t.Fatal("fixture has no index: want the lexical-index note")
	}
	var wg sync.WaitGroup
	results := make([]*Result, 4)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], _ = Search(root, Options{Query: "deploy", Limit: 50})
		}()
	}
	wg.Wait()
	for i, r := range results {
		if r == nil || !slices.Equal(r.Warnings, first.Warnings) {
			t.Errorf("call %d warnings = %v, want %v", i, r.Warnings, first.Warnings)
		}
	}
	// A query without a term is answered before any arm runs: no note at all.
	empty, err := Search(root, Options{Query: "!!", Limit: 50})
	if err != nil || !empty.Empty || len(empty.Warnings) != 0 || len(empty.Hits) != 0 {
		t.Errorf("empty query: result %+v, err %v; want Empty and no warnings", empty, err)
	}
}

// A hit carries what a screen shows: the absolute path is <root>/<path>.md, the bundle is the
// first path segment.
func TestSearchHitFields(t *testing.T) {
	t.Setenv("VOYAGE_API_KEY", "")
	root := fixtureRoot(t)
	r, err := Search(root, Options{Query: "deploy", Limit: 50})
	if err != nil || len(r.Hits) == 0 {
		t.Fatalf("hits = %d, err %v; want hits", len(r.Hits), err)
	}
	for _, h := range r.Hits {
		if want := filepath.Join(root, h.Path+".md"); h.Abs != want {
			t.Errorf("Abs = %q, want %q", h.Abs, want)
		}
		if want := h.Path[:len(h.Bundle)]; h.Bundle != want || h.Path[len(h.Bundle)] != '/' {
			t.Errorf("Bundle = %q of path %q", h.Bundle, h.Path)
		}
		if h.Title == "" || h.Tier == "" {
			t.Errorf("hit %+v lacks title or tier", h)
		}
	}
}

// The literal ranking guard (S1): the exact query for the token in title, heading and body of the
// S1 fixture puts that fixture first, ahead of S2 to S4 and every other concept.
func TestLiteralS1RanksFirst(t *testing.T) {
	t.Setenv("VOYAGE_API_KEY", "")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".okf.toml"), nil, 0o644); err != nil { // a catalogue, not one bundle
		t.Fatal(err)
	}
	if _, err := evalfixture.Seed(root); err != nil {
		t.Fatal(err)
	}
	r, err := Search(root, Options{Query: evalfixture.SeedToken + " ceiling", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	want := evalfixture.CorrectBundle + "/" + evalfixture.Prefix + "s1"
	var got []string
	for _, h := range r.Hits {
		got = append(got, h.Path)
	}
	if len(got) == 0 || got[0] != want {
		t.Fatalf("hit order = %v; want %s first", got, want)
	}
}

// §5.5: the record of a hit carries one string `staleness`, never the bool `stale`, and a
// malformed stale_after is never fresh.
func TestHitRecordCarriesStaleness(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for stale_after, want := range map[string]string{
		"2999-01-01T00:00:00Z": "fresh", "": "fresh", "2000-01-01": "stale", "soon": "malformed",
	} {
		text := "---\ntype: Note\n"
		if stale_after != "" {
			text += "stale_after: " + stale_after + "\n"
		}
		fm := frontmatter.Read(text + "---\n").Data()
		record := hitRecord(1, &rank.Hit{Path: "b/x", Provenance: "lexical", FM: fm}, false, 1, now)
		if got, _ := record.Get("staleness"); got != want {
			t.Errorf("stale_after %q: staleness %v, want %s", stale_after, got, want)
		}
		if _, has := record.Get("stale"); has {
			t.Errorf("stale_after %q: record still carries `stale`", stale_after)
		}
	}
}
