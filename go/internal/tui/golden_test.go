package tui

import (
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/find"
)

// goldenHits are hits written out by hand, so the frames hold no temporary path and no date.
func goldenHits() []find.Hit {
	return []find.Hit{
		{Path: "handbook/ops/deploy", Abs: testRoot + "/handbook/ops/deploy.md", Bundle: "handbook", Title: "Deploy runbook",
			Type: "runbook", Description: "How to deploy: build, ship, verify", Snippet: "Run the pipeline, then verify the rollout.",
			Tags: []string{"ops", "deploy"}, Provenance: "lexical", Tier: "human-reviewed", Staleness: "no"},
		{Path: "handbook/onboarding", Abs: testRoot + "/handbook/onboarding.md", Bundle: "handbook", Title: "Onboarding",
			Type: "guide", Description: "First week checklist", Tags: []string{"onboarding"}, Provenance: "lexical", Tier: "human-reviewed", Staleness: "no"},
		{Path: "recipes/soup", Abs: testRoot + "/recipes/soup.md", Bundle: "recipes", Title: "Leek soup",
			Type: "recipe", Description: "Soup of leeks", Tags: []string{"food", "soup"}, Provenance: "semantic", Tier: "agent-generated", Staleness: "stale"},
	}
}

// goldenSearch is the search view on goldenHits with the focus on the list and the snapshot loaded.
func goldenSearch(t *testing.T) model {
	t.Helper()
	m := sized(t, nil)
	hits := goldenHits()
	m.snap = snapshot{root: testRoot, hits: hits, loaded: true}
	m = m.showHits(hits, len(hits))
	m.focus = focusList
	return m
}

// The search view with hits and the preview of the first, the tag menu of the filter bar, the root
// menu and the agent picker: the four overlays and panes the other goldens do not cover.
func TestSearchAndMenuGoldens(t *testing.T) {
	m := goldenSearch(t)
	assertGolden(t, "search_hits", m)

	menu := m
	menu.filters.field = fieldTag
	menu.filters.options[fieldTag] = []string{"deploy", "food", "onboarding", "ops", "soup"} // the catalogue root does not exist
	menu.filters.loaded = true
	menu, _ = menu.openFilterField()
	if menu.overlay != overlayFilterMenu {
		t.Fatalf("overlay %v, want the tag menu", menu.overlay)
	}
	assertGolden(t, "filter_menu_tags", menu)

	root, _ := m.openRootMenu()
	root.rootMenu.roots = []string{testRoot, "/srv/notes", "/home/u/knowledge"}
	assertGolden(t, "root_menu", root)

	assertGolden(t, "agents", withAgents(m))
}
