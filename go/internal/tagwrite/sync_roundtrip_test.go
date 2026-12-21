package tagwrite_test

import (
	"strings"
	"testing"
)

const (
	endMark   = "<!-- /okf:sync -->"
	openInPay = "<!-- okf:sync id=in source=/own/other.md hash=abcdef012345 -->"
)

// Canon payloads the consumer scan cannot read back as one block: sync-insert and sync-update refuse
// them, because the block they wrote would end early or turn malformed and a forced refresh would
// then duplicate text.
var unreadablePayloads = map[string]string{
	"end marker with a trailing space": "A\n" + endMark + " \nB",
	"bare end marker at line start":    "A\n" + endMark + "\nB",
	"opener in the payload":            "A\n" + openInPay + "\nB",
	"fence that never closes":          "```bash\nrun it",
	"end marker in a %% comment":       "A\n%%\n" + endMark + "\n%%\nDone.",
	"end marker in an html comment":    "A\n<!--\n" + endMark + "\n-->\nDone.",
}

func TestSyncInsertRefusesPayloadThatDoesNotReadBack(t *testing.T) {
	for name, payload := range unreadablePayloads {
		root := syncCatalogue(t, payload)
		before := read1(t, root, "cons/sub/c.md")
		_, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply")
		if err == nil || read1(t, root, "cons/sub/c.md") != before {
			t.Errorf("%s: want a refusal and an untouched page, got %v", name, err)
		}
	}
}

func TestSyncUpdateRefusesPayloadThatDoesNotReadBack(t *testing.T) {
	for name, payload := range unreadablePayloads {
		root := syncCatalogue(t, relPayload)
		if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
			t.Fatal(err)
		}
		inserted := read1(t, root, "cons/sub/c.md")
		writeAll(t, root, map[string]string{"own/owner.md": ownerWith(payload)})
		for _, args := range [][]string{{"sync-update", "--apply"}, {"sync-update", "--force", "--apply"}} {
			out, _ := runErr(t, root, args...)
			if got := read1(t, root, "cons/sub/c.md"); got != inserted {
				t.Errorf("%s: %v changed the page:\n%s", name, args, got)
			}
			if !strings.Contains(out, "does not read back") {
				t.Errorf("%s: %v does not name the reason on the row:\n%s", name, args, out)
			}
		}
	}
}

// Mixed line endings: a lone CR before the real end marker and a stray end marker in a comment
// later. The scan of the decoded text and the stored bytes read different payloads; the page stays.
func TestSyncUpdateLeavesMixedEndingPageAlone(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	inserted := read1(t, root, "cons/sub/c.md")
	cut := strings.LastIndex(inserted, "\n"+endMark)
	mixed := inserted[:cut] + "\r" + endMark + "\n\nMy notes.\n\n%%\n" + endMark + "\n%%\n"
	writeAll(t, root, map[string]string{"cons/sub/c.md": mixed, "own/owner.md": ownerWith("changed payload")})
	runErr(t, root, "sync-update", "--apply")
	if got := read1(t, root, "cons/sub/c.md"); got != mixed {
		t.Errorf("a mixed-ending page was rewritten:\n%q", got)
	}
}
