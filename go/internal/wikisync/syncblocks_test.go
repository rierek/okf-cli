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

const (
	quotedOpen = "<!-- okf:sync id=x source=/kc/a.md hash=000000000000 -->"
	quotedEnd  = "<!-- /okf:sync -->"
)

func TestParseSyncBlocksQuotedEndMarkerInPayload(t *testing.T) {
	payload := "intro\n```text\n" + quotedOpen + "\n<!-- okf:sync-body -->\nq\n" + quotedEnd + "\n```\nDone."
	body := "<!-- okf:sync id=r source=/kc/o.md hash=abcdef012345 -->\n<!-- okf:sync-body -->\n" +
		payload + "\n<!-- /okf:sync -->\nafter\n"
	got := ParseSyncBlocks(body)
	if len(got) != 1 || got[0].Malformed || got[0].Payload != "\n"+payload+"\n" {
		t.Fatalf("want one block holding the whole payload, got %+v", got)
	}
	if !strings.HasSuffix(body[got[0].Start:got[0].End], "<!-- /okf:sync -->") || got[0].End != len(body)-len("\nafter\n") {
		t.Fatalf("block ends at %d, want the real end marker", got[0].End)
	}
}

func TestParseSyncBlocksQuotedEndMarkerBehindBrokenBlock(t *testing.T) {
	// The real block lost its end marker; user notes and a fenced example follow.
	body := "<!-- okf:sync id=r source=/kc/o.md hash=abcdef012345 -->\n<!-- okf:sync-body -->\nP\n\nmy notes\n\n" +
		"```text\n" + quotedEnd + "\n```\n"
	got := ParseSyncBlocks(body)
	if len(got) != 1 || !got[0].Malformed {
		t.Fatalf("want one malformed block, got %+v", got)
	}
}
