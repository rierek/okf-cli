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
