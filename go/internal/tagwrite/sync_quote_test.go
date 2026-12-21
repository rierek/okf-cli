package tagwrite_test

import (
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/okferr"
)

const (
	brokenOpen = "<!-- okf:sync id=blk source=/own/owner.md hash=abcdef012345 -->\n<!-- okf:sync-body -->\n"
	quotedEnd  = "```text\n<!-- /okf:sync -->\n```\n"
)

// A real block lost its end marker; a quoted end marker in a fence follows. The block is malformed,
// so sync-update writes nothing, with or without --force.
func TestSyncUpdateNeverWritesBehindQuotedEndMarker(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	notes := fm + "\n" + brokenOpen + "old\n\nmy own notes\n\n" + quotedEnd
	writeAll(t, root, map[string]string{"cons/sub/c.md": notes})
	if out, _ := runErr(t, root, "sync-status"); !strings.Contains(out, "malformed") {
		t.Errorf("not reported malformed:\n%s", out)
	}
	for _, args := range [][]string{{"sync-update", "--apply"}, {"sync-update", "--force", "--apply"}} {
		runErr(t, root, args...)
		if got := read1(t, root, "cons/sub/c.md"); got != notes {
			t.Errorf("%v changed the page:\n%s", args, got)
		}
	}
}

// sync-insert refuses a consumer whose open fence would swallow the appended block.
func TestSyncInsertRefusesOpenFenceInConsumer(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	open := fm + "\n```bash\nrun it\n"
	writeAll(t, root, map[string]string{"cons/sub/c.md": open})
	_, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply")
	if err == nil || okferr.As(err).Code() == 0 || read1(t, root, "cons/sub/c.md") != open {
		t.Errorf("want a refusal and an untouched page, got %v", err)
	}
}

// sync-insert refuses a canon payload with an unclosed fence: it would open a fence in every consumer.
func TestSyncInsertRefusesUnclosedFenceInPayload(t *testing.T) {
	root := syncCatalogue(t, "```bash\nrun it")
	before := read1(t, root, "cons/sub/c.md")
	_, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply")
	if err == nil || read1(t, root, "cons/sub/c.md") != before {
		t.Errorf("want a refusal and an untouched page, got %v", err)
	}
}

const calloutPayload = "How a block ends:\n> [!example]\n> ```text\n> <!-- /okf:sync -->\n> ```\nDone."

func ownerWith(payload string) string {
	return fm + "\n<!-- okf:canon id=blk -->\n" + payload + "\n<!-- /okf:canon -->\n"
}

// A quoted end marker in a callout fence is not an end marker: the block reads as it was written,
// and a forced refresh neither reports it modified nor adds a copy of the tail.
func TestSyncBlockWithEndMarkerQuotedInCalloutStaysWhole(t *testing.T) {
	root := syncCatalogue(t, calloutPayload)
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	inserted := read1(t, root, "cons/sub/c.md")
	if out, _ := runErr(t, root, "sync-status"); !strings.Contains(out, "1 synced, 0 source-changed, 0 consumer-modified") {
		t.Errorf("block not synced after insert:\n%s", out)
	}
	runErr(t, root, "sync-update", "--force", "--apply")
	if got := read1(t, root, "cons/sub/c.md"); got != inserted {
		t.Errorf("forced refresh changed a current block:\n%s", got)
	}
}

// A real block lost its end marker; own notes and a callout that quotes one follow. Nothing writes.
func TestSyncUpdateKeepsNotesBehindQuotedEndMarkerInCallout(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	notes := fm + "\n" + brokenOpen + "old\n\nmy own notes\n\n> [!example]\n> ```text\n> <!-- /okf:sync -->\n> ```\n"
	writeAll(t, root, map[string]string{"cons/sub/c.md": notes})
	runErr(t, root, "sync-update", "--force", "--apply")
	if got := read1(t, root, "cons/sub/c.md"); got != notes {
		t.Errorf("forced refresh changed the page:\n%s", got)
	}
}

// sync-update never copies a canon payload with an unclosed fence into a consumer: the block would
// turn malformed and hide every block behind it. The block is reported unresolvable.
func TestSyncUpdateRefusesUnclosedFenceInPayload(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	inserted := read1(t, root, "cons/sub/c.md")
	writeAll(t, root, map[string]string{"own/owner.md": ownerWith("```bash\nrun it")})
	for _, args := range [][]string{{"sync-update", "--apply"}, {"sync-update", "--force", "--apply"}} {
		out, _ := runErr(t, root, args...)
		if got := read1(t, root, "cons/sub/c.md"); got != inserted {
			t.Errorf("%v wrote an unclosed fence into the consumer:\n%s", args, got)
		}
		if !strings.Contains(out, "unresolvable") && !strings.Contains(out, "never closes") {
			t.Errorf("%v does not report the block:\n%s", args, out)
		}
	}
}

// A consumer with lone-CR line endings: the stored bytes carry no line start the markers can anchor
// to, so the splice and the scan disagree and the page is left as it is.
func TestSyncUpdateLeavesLoneCRPageAlone(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	cr := strings.ReplaceAll(read1(t, root, "cons/sub/c.md"), "\n", "\r")
	writeAll(t, root, map[string]string{"cons/sub/c.md": cr, "own/owner.md": ownerWith("changed payload")})
	runErr(t, root, "sync-update", "--apply")
	if got := read1(t, root, "cons/sub/c.md"); got != cr {
		t.Errorf("a lone-CR page was rewritten:\n%q", got)
	}
}
