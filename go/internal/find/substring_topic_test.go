package find

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rierek/okf-cli/go/internal/rank"
)

// The substring scan scales the score of a topic-work page unless --where names `type`, and the
// lexical lead (rank.Confident) follows the scaled score: 6 against 4 leads raw, not as 3.6.
func TestSubstringFallbackDemotesTopicWork(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"ref.md":   "---\ntype: Runbook\ntitle: Zeta\n---\nzeta\n",
		"topic.md": "---\ntype: Activity\ntitle: Zeta\ntags: [zeta]\n---\nzeta\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, expr string
		order      []string
		confident  bool
	}{
		{"no type filter", "", []string{"ref", "topic"}, false},
		{"type filter", "type in (Runbook, Activity)", []string{"topic", "ref"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var expr *string
			if c.expr != "" {
				expr = &c.expr
			}
			filters, err := Compile(root, expr, true)
			if err != nil {
				t.Fatal(err)
			}
			hits, err := substringRanking(root, []string{"zeta"}, 10, filters)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, h := range hits {
				got = append(got, h.Path)
			}
			if !slices.Equal(got, c.order) || rank.Confident(hits) != c.confident {
				t.Errorf("order %q confident %v, want %q and %v", got, rank.Confident(hits), c.order, c.confident)
			}
		})
	}
}
