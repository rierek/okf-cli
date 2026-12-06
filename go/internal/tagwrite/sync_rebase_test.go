package tagwrite_test

import (
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/wikisync"
)

// sync-insert rebases every link of the payload from the owner to the consumer.
func TestSyncInsertRebasesLinks(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	got := read1(t, root, "cons/sub/c.md")
	want := "See [t](../../own/target.md) and [u](../../own/other.md) and [s](../../own/target.md#sec) and [x](https://x.org/a)."
	if !strings.Contains(got, want) {
		t.Errorf("payload not rebased:\n%s", got)
	}
	if out, err := runErr(t, root, "sync-status"); err != nil || !strings.Contains(out, "synced") {
		t.Errorf("sync-status: %v\n%s", err, out)
	}
}

// A block materialised before the change (catalogue-rooted links, hash over those bytes) is
// current; so is its relative-form twin; sync-update reformats it and counts it.
func TestSyncUpdateReformatsLinkFormOnly(t *testing.T) {
	root := syncCatalogue(t, legacyPayload)
	// the old byte copy: catalogue-rooted links, marker hash over the payload as it stands
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	legacyCopy := fm + "\nBody.\n\n" + oldBlock(t, root, legacyPayload) + "\n"
	writeAll(t, root, map[string]string{"cons/sub/c.md": legacyCopy})
	out, err := runErr(t, root, "sync-status")
	if err != nil || !strings.Contains(out, "synced") {
		t.Fatalf("the old marker is not current: %v\n%s", err, out)
	}
	// the owner now writes relative links: same files, same hash
	writeAll(t, root, map[string]string{"own/owner.md": fm + "\n<!-- okf:canon id=blk -->\n" + relPayload + "\n<!-- /okf:canon -->\n"})
	if out, err = runErr(t, root, "sync-status"); err != nil || !strings.Contains(out, "synced") {
		t.Fatalf("link form made the block drift: %v\n%s", err, out)
	}
	out, err = runErr(t, root, "sync-update", "--apply")
	if err != nil || !strings.Contains(out, "updated 0 blocks, 1 reformatted") {
		t.Fatalf("sync-update: %v\n%s", err, out)
	}
	if !strings.HasSuffix(out, "\nNext: okf sync-status\n") {
		t.Errorf("an applied sync-update does not end with the sync-status step:\n%s", out)
	}
	if got := read1(t, root, "cons/sub/c.md"); !strings.Contains(got, "[t](../../own/target.md)") || strings.Contains(got, "](/own/") {
		t.Errorf("consumer not reformatted:\n%s", got)
	}
	if out, err = runErr(t, root, "sync-update"); err != nil || strings.Contains(out, "reformat") {
		t.Errorf("a second sync-update has work: %v\n%s", err, out)
	}
}

// oldBlock is the block as the code before the rebase wrote it: the payload bytes, hashed as they are.
func oldBlock(t *testing.T, root, payload string) string {
	t.Helper()
	cur := read1(t, root, "cons/sub/c.md")
	i := strings.Index(cur, "<!-- okf:sync ")
	j := strings.Index(cur[i:], " hash=")
	hash := cur[i+j+len(" hash=") : i+j+len(" hash=")+12]
	return "<!-- okf:sync id=blk source=/own/owner.md hash=" + hash + " -->\n> [!quote] Synchronisiert aus `/own/owner.md` — Canon-Owner, hier nicht bearbeiten.\n" +
		"<!-- okf:sync-body -->\n" + payload + "\n<!-- /okf:sync -->"
}

// A hand edit is still reported and never overwritten.
func TestSyncUpdateKeepsHandEdits(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(read1(t, root, "cons/sub/c.md"), "See [t]", "I changed [t]", 1)
	writeAll(t, root, map[string]string{"cons/sub/c.md": edited})
	out, err := runErr(t, root, "sync-status")
	if !strings.Contains(out, "consumer-modified") {
		t.Errorf("hand edit not reported: %v\n%s", err, out)
	}
	_, err = runErr(t, root, "sync-update", "--apply")
	if okferr.As(err).Code() != 5 || read1(t, root, "cons/sub/c.md") != edited {
		t.Errorf("sync-update: %v; file changed: %v", err, read1(t, root, "cons/sub/c.md") != edited)
	}
}

// A marker from before link normalization hashes the payload as written: it stays current whatever
// the links resolve to (a dangling one, a file named like a link title), and sync-update keeps the
// dangling link as written.
func TestSyncUpdateLegacyMarkerStaysCurrent(t *testing.T) {
	payload := "See [g](/own/gone.md) and [p](/own/a(1).md)."
	root := syncCatalogue(t, payload)
	writeAll(t, root, map[string]string{
		"own/a(1).md": fm,
		"cons/sub/c.md": fm + "\nBody.\n\n<!-- okf:sync id=blk source=/own/owner.md hash=" + wikisync.SyncHash(payload) +
			" -->\n> [!quote] Synchronisiert aus `/own/owner.md` — Canon-Owner, hier nicht bearbeiten.\n<!-- okf:sync-body -->\n" +
			payload + "\n<!-- /okf:sync -->\n",
	})
	if out, err := runErr(t, root, "sync-status"); err != nil || !strings.Contains(out, "1 synced, 0 source-changed, 0 consumer-modified, 0 both-changed") {
		t.Fatalf("legacy marker is not current: %v\n%s", err, out)
	}
	if out, err := runErr(t, root, "sync-update", "--apply"); err != nil {
		t.Fatalf("sync-update: %v\n%s", err, out)
	}
	got := read1(t, root, "cons/sub/c.md")
	if !strings.Contains(got, "[g](../../own/gone.md)") || !strings.Contains(got, "[p](../../own/a%281%29.md)") {
		t.Errorf("payload after sync-update:\n%s", got)
	}
	if out, err := runErr(t, root, "sync-status"); err != nil || !strings.Contains(out, "1 synced, 0 source-changed, 0 consumer-modified, 0 both-changed") {
		t.Errorf("not synced after sync-update: %v\n%s", err, out)
	}
}

// A relative link whose target lies outside every bundle is re-relativised for the consumer's depth.
func TestSyncInsertRebasesLinkLeavingTheCatalogueBundles(t *testing.T) {
	root := syncCatalogue(t, "See [d](../docs/x.md).")
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	if got := read1(t, root, "cons/sub/c.md"); !strings.Contains(got, "See [d](../../docs/x.md).") {
		t.Errorf("link leaving the bundle not rebased:\n%s", got)
	}
	if out, err := runErr(t, root, "sync-status"); err != nil || !strings.Contains(out, "1 synced, 0 source-changed, 0 consumer-modified, 0 both-changed") {
		t.Errorf("sync-status: %v\n%s", err, out)
	}
}

// A relative link that misses is rebased by its lexical target like one that hits, and stays synced.
func TestSyncInsertRebasesRelativeMiss(t *testing.T) {
	root := syncCatalogue(t, "See [m](missing.md#x).")
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	if got := read1(t, root, "cons/sub/c.md"); !strings.Contains(got, "See [m](../../own/missing.md#x).") {
		t.Errorf("relative miss not rebased:\n%s", got)
	}
	if out, err := runErr(t, root, "sync-status"); err != nil || !strings.Contains(out, "1 synced, 0 source-changed, 0 consumer-modified, 0 both-changed") {
		t.Errorf("sync-status: %v\n%s", err, out)
	}
}

// Owner and consumer in one legacy bundle: a rooted miss is rebased relative, so both read it alike
// and the block is synced after sync-update.
func TestSyncUpdateRootedMissInSharedLegacyBundle(t *testing.T) {
	root := syncCatalogue(t, "x")
	writeAll(t, root, map[string]string{
		"lg/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"lg/a.md":     fm + "\n<!-- okf:canon id=blk -->\nSee [m](/lg/gone.md).\n<!-- /okf:canon -->\n",
		"lg/sub/b.md": fm + "\nBody.\n",
	})
	if out, err := runErr(t, root, "sync-insert", "lg/sub/b", "lg/a", "blk", "--apply"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := read1(t, root, "lg/sub/b.md"); !strings.Contains(got, "See [m](../gone.md).") {
		t.Errorf("consumer:\n%s", got)
	}
	writeAll(t, root, map[string]string{"lg/a.md": fm + "\n<!-- okf:canon id=blk -->\nSee [m](/lg/gone.md) again.\n<!-- /okf:canon -->\n"})
	if out, err := runErr(t, root, "sync-update", "--apply"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out, err := runErr(t, root, "sync-status")
	if err != nil || !strings.Contains(out, "lg/sub/b.md") || strings.Contains(out, "consumer-modified  lg/") {
		t.Errorf("sync-status: %v\n%s", err, out)
	}
	if !strings.Contains(out, "synced  lg/sub/b.md") {
		t.Errorf("lg/sub/b.md not synced:\n%s", out)
	}
}
