package wikisync

import (
	"strings"
	"testing"
)

const realBlock = "<!-- okf:sync id=r source=/kc/o.md hash=abcdef012345 -->\n<!-- okf:sync-body -->\nP\n<!-- /okf:sync -->"

func TestParseSyncBlocksIgnoresCodeQuotes(t *testing.T) {
	body := "```text\n<!-- okf:sync id=n source=/kc-gov/o.md ... -->\n```\n" +
		"inline `<!-- okf:sync id=i source=/kc/x.md hash=abcdef012345 -->` here\n\n" + realBlock + "\n"
	got := ParseSyncBlocks(body)
	if len(got) != 1 || got[0].ID != "r" || got[0].Malformed {
		t.Fatalf("want only the real block, got %+v", got)
	}
	if !strings.HasPrefix(body[got[0].Start:got[0].End], "<!-- okf:sync id=r") {
		t.Fatalf("bad span %d..%d", got[0].Start, got[0].End)
	}
}
