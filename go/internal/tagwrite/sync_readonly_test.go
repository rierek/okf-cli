package tagwrite_test

import (
	"strings"
	"testing"
)

// A consumer in a published or external bundle counts as read_only for every status and raises no
// drift exit.
func TestSyncUpdateCountsReadOnlyConsumers(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	writeAll(t, root, map[string]string{".okf.toml": "[published]\ncons = \"/src/cons\"\n"})
	// a published consumer, edited by hand, and one whose owner is gone
	writeAll(t, root, map[string]string{
		"cons/sub/c.md":       fm + "\n<!-- okf:sync id=blk source=/own/owner.md hash=000000000000 -->\n> [!quote] x\n<!-- okf:sync-body -->\nlocal\n<!-- /okf:sync -->\n",
		"cons/sub/other-c.md": fm + "\n<!-- okf:sync id=gone source=/own/missing.md hash=000000000000 -->\n> [!quote] x\n<!-- okf:sync-body -->\nlocal\n<!-- /okf:sync -->\n",
	})
	before := read1(t, root, "cons/sub/c.md")
	out, err := runErr(t, root, "sync-update", "--apply")
	if err != nil {
		t.Fatalf("sync-update: %v\n%s", err, out)
	}
	if !strings.Contains(out, "read-only      cons  (published copy of /src/cons") || read1(t, root, "cons/sub/c.md") != before {
		t.Errorf("output:\n%s", out)
	}
	if strings.Contains(out, "refused ") || strings.Contains(out, "source-missing") {
		t.Errorf("a read-only consumer was reported as drift:\n%s", out)
	}
}
