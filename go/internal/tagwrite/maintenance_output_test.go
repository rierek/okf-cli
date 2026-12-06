package tagwrite_test

import (
	"strings"
	"testing"
)

func TestSyncInsertOutputNamesTheNextStep(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	out, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk")
	if err != nil {
		t.Fatal(err)
	}
	want := "would insert   cons/sub/c.md   /own/owner.md#blk\nsync-insert: would insert 1 block\nNext: okf sync-insert cons/sub/c own/owner blk --apply\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("preview lacks %q:\n%s", want, out)
	}
	out, err = runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply")
	if err != nil {
		t.Fatal(err)
	}
	want = "inserted       cons/sub/c.md   /own/owner.md#blk\nsync-insert: inserted 1 block\nNext: okf sync-status\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("applied run lacks %q:\n%s", want, out)
	}
	if out, err = runErr(t, root, "sync-update"); err != nil || out != "sync-update: would update 0 blocks, 0 refused, 0 unresolvable\n" {
		t.Errorf("a current block has no Next: %v\n%s", err, out)
	}
}

func TestMigrateOutputListsStepsAndNextStep(t *testing.T) {
	root := t.TempDir()
	writeAll(t, root, map[string]string{".okf.toml": "", "b/index.md": "---\nokf_version: \"0.2\"\n---\n",
		"b/a.md": "---\ntype: Note\nstatus: active\n---\nx\n"})
	gitIn(t, root, "a@b.c", "init", "-q")
	gitIn(t, root, "a@b.c", "add", "-A")
	gitIn(t, root, "a@b.c", "commit", "-q", "-m", "fixture")
	out, err := runErr(t, root, "migrate")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Step       Files  Changes\nstatus     1      status values to their spec 0.3 decision\n",
		"version    1      `okf_version` of the bundle to 0.3\n",
		"  active -> stable (1 file)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("preview lacks %q:\n%s", want, out)
		}
	}
	if want := "migrate: would migrate 2 files, 0 findings\nNext: okf migrate --apply\n"; !strings.HasSuffix(out, want) {
		t.Errorf("preview lacks %q:\n%s", want, out)
	}
	out, err = runErr(t, root, "migrate", "--apply")
	if err != nil {
		t.Fatal(err)
	}
	if want := "migrate: migrated 2 files, 0 findings\nNext: okf check\n"; !strings.HasSuffix(out, want) {
		t.Errorf("applied run lacks %q:\n%s", want, out)
	}
}

func TestRegistryConvertOutputNamesTheNextStep(t *testing.T) {
	root := t.TempDir()
	writeAll(t, root, map[string]string{"TAGS.md": "| Tag | Description |\n|-----|-------------|\n| `alpha` | first |\n"})
	out, err := runErr(t, root, "registry", "convert", "TAGS.md", "--to", "block")
	if err != nil {
		t.Fatal(err)
	}
	if want := "registry convert: would rewrite 1 entry in TAGS.md as block\nNext: okf registry convert TAGS.md --to block --apply\n"; !strings.HasSuffix(out, want) {
		t.Errorf("preview lacks %q:\n%s", want, out)
	}
	out, err = runErr(t, root, "registry", "convert", "TAGS.md", "--to", "block", "--apply")
	if err != nil {
		t.Fatal(err)
	}
	if want := "registry convert: rewrote 1 entry in TAGS.md as block\n"; !strings.HasSuffix(out, want) {
		t.Errorf("applied run lacks %q (and no Next):\n%s", want, out)
	}
}

func TestSyncStatusAndUpdateNameTheNextStep(t *testing.T) {
	root := syncCatalogue(t, relPayload)
	if _, err := runErr(t, root, "sync-insert", "cons/sub/c", "own/owner", "blk", "--apply"); err != nil {
		t.Fatal(err)
	}
	out, err := runErr(t, root, "sync-status")
	if err != nil || !strings.HasSuffix(out, "\nsync-status: 1 synced, 0 source-changed, 0 consumer-modified, 0 both-changed, 0 source-missing, 0 malformed\n") {
		t.Fatalf("a synced block has no Next: %v\n%s", err, out)
	}
	writeAll(t, root, map[string]string{"own/owner.md": fm + "\n<!-- okf:canon id=blk -->\nChanged.\n<!-- /okf:canon -->\n"})
	out, err = runErr(t, root, "sync-status")
	if err == nil {
		t.Error("an outdated block is drift")
	}
	if want := "Status          Consumer       Block\nsource-changed  cons/sub/c.md  /own/owner.md#blk\nsync-status: 0 synced, 1 source-changed, 0 consumer-modified, 0 both-changed, 0 source-missing, 0 malformed\nNext: okf sync-update\n"; !strings.HasSuffix(out, want) {
		t.Errorf("sync-status lacks %q:\n%s", want, out)
	}
	out, err = runErr(t, root, "sync-update")
	if err != nil {
		t.Fatal(err)
	}
	if want := "sync-update: would update 1 block, 0 refused, 0 unresolvable\nNext: okf sync-update --apply\n"; !strings.HasSuffix(out, want) {
		t.Errorf("sync-update lacks %q:\n%s", want, out)
	}
	if !strings.Contains(out, "would update   cons/sub/c.md   /own/owner.md#blk\n") {
		t.Errorf("sync-update rows:\n%s", out)
	}
}

func TestWikilinksNamesUnresolvedAsNextStep(t *testing.T) {
	root := t.TempDir()
	writeAll(t, root, map[string]string{".okf.toml": "", "b/index.md": "---\nokf_version: \"0.3\"\n---\n",
		"b/a.md": fm + "\nSee [[b]] and [[nowhere]].\n"})
	out, err := runErr(t, root, "wikilinks")
	if err != nil {
		t.Fatal(err)
	}
	if want := "wikilinks: 2 links, 0 resolved, 0 ambiguous, 2 unresolved\nNext: okf wikilinks --unresolved\n"; !strings.HasSuffix(out, want) {
		t.Errorf("wikilinks lacks %q:\n%s", want, out)
	}
	out, err = runErr(t, root, "wikilinks", "--unresolved")
	if err != nil || strings.Contains(out, "Next:") {
		t.Errorf("the filtered listing has no Next: %v\n%s", err, out)
	}
}
