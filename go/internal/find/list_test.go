package find

import (
	"slices"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/pytext"
)

func TestListFilterByTagSortedByTitle(t *testing.T) {
	root := fixtureRoot(t)
	all, err := List(root, nil)
	if err != nil || len(all) == 0 {
		t.Fatalf("List(nil) = %d hits, err %v", len(all), err)
	}
	want := 0
	for _, h := range all {
		if slices.Contains(h.Tags, "ops") {
			want++
		}
	}
	if want == 0 || want == len(all) {
		t.Fatalf("fixture: %d of %d concepts tagged ops; test needs a proper subset", want, len(all))
	}
	expr := "tag = ops"
	filters, err := Compile(root, &expr, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := List(root, filters)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != want {
		t.Fatalf("tag = ops: %d hits, want %d", len(got), want)
	}
	for i, h := range got {
		if !slices.Contains(h.Tags, "ops") || h.Provenance != "list" {
			t.Errorf("hit %q: tags %v provenance %q", h.Path, h.Tags, h.Provenance)
		}
		if i > 0 && pytext.Casefold(got[i-1].Title) > pytext.Casefold(h.Title) {
			t.Errorf("not sorted: %q before %q", got[i-1].Title, h.Title)
		}
	}
}

// Every hit of a Lexical search is lexical. That the endpoint is never called is the test of
// TestSearchLexicalNeverCallsTheEmbeddingEndpoint: this fixture has no vector store.
func TestSearchLexicalOnly(t *testing.T) {
	root := fixtureRoot(t)
	r, err := Search(root, Options{Query: "deploy", Limit: 50, Lexical: true})
	if err != nil || len(r.Hits) == 0 {
		t.Fatalf("result %v, err %v; want hits", r, err)
	}
	for _, h := range r.Hits {
		if h.Provenance != "lexical" {
			t.Errorf("hit %q provenance %q, want lexical", h.Path, h.Provenance)
		}
	}
}
