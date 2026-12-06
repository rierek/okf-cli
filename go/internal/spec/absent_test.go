package spec

import (
	"testing"

	"go.yaml.in/yaml/v3"
)

func node(t *testing.T, src string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Content[0]
}

func TestAbsentAndAsList(t *testing.T) {
	for _, tc := range []struct {
		src    string
		absent bool
		items  int
	}{
		{"null", true, 0},
		{"~", true, 0},
		{`""`, true, 0},
		{`''`, true, 0},
		{"[]", true, 0},
		{`"  "`, false, 1},
		{"{}", false, 1},
		{"a", false, 1},
		{"0", false, 1},
		{"false", false, 1},
		{"{k: v}", false, 1},
		{"[a, b]", false, 2},
		{"[null]", false, 1},
	} {
		n := node(t, tc.src)
		if got := Absent(n); got != tc.absent {
			t.Errorf("Absent(%s) = %v, want %v", tc.src, got, tc.absent)
		}
		if got := len(AsList(n)); got != tc.items {
			t.Errorf("len(AsList(%s)) = %d, want %d", tc.src, got, tc.items)
		}
	}
	if !Absent(nil) || AsList(nil) != nil {
		t.Error("a missing value is absent with no items")
	}
}

func TestVerifiedEntriesBareMapping(t *testing.T) {
	fm := node(t, "verified: {by: human:a, at: 2026-01-01T00:00:00Z}")
	entries, ok := VerifiedEntries(fm)
	if !ok || len(entries) != 1 {
		t.Errorf("entries %d ok %v", len(entries), ok)
	}
	if tier := TrustTier(fm); tier != "human-reviewed" {
		t.Errorf("tier %q", tier)
	}
}
