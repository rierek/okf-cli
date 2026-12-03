package glossary

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// The remove tests run on the impact host (impact_test.go): a owns Alpha > Beta > Leaf, Methods
// (member Alpha) and more; b, c and d depend on it. editHost rewrites a register of the host.
func removeFrom(t *testing.T, root, query string) *RemovePlan {
	t.Helper()
	set, err := OpenHost(root)
	if err != nil {
		t.Fatal(err)
	}
	rp, err := set.PlanRemove(root, query)
	if err != nil {
		t.Fatalf("remove %s: %v", query, err)
	}
	return rp
}

func editHost(t *testing.T, mapped, file string, edit func(string) string) string {
	t.Helper()
	host := impactHost(t, mapped, impactRoot)
	path := filepath.Join(host, file)
	text := impactA
	if strings.HasPrefix(file, "b/") {
		text = impactB
	}
	writeFile(t, path, edit(text))
	return host
}

func refusalTexts(rp *RemovePlan) string {
	var out []string
	for _, r := range rp.Refusals {
		out = append(out, r.Message)
	}
	return strings.Join(out, "\n")
}

func wantRefused(t *testing.T, rp *RemovePlan, places ...string) {
	t.Helper()
	if !rp.Refused() || len(rp.Changes) != 0 {
		t.Fatalf("remove must refuse and plan no change: %+v", rp.Changes)
	}
	got := refusalTexts(rp)
	for _, place := range places {
		if !strings.Contains(got, place) {
			t.Errorf("the refusal lacks the place %q:\n%s", place, got)
		}
	}
}

func wantTombstone(t *testing.T, rp *RemovePlan, id string) {
	t.Helper()
	if rp.Refused() || len(rp.Changes) != 1 {
		t.Fatalf("remove must plan the tombstone, got refusals %v", refusalTexts(rp))
	}
	c := rp.Changes[0]
	if c.Op != OpReplace || c.ID != id || c.Entry.JSON() != `{"id": "`+id+`", "kind": "removed"}` {
		t.Errorf("tombstone: %+v %s", c, c.Entry.JSON())
	}
}

// Criteria 1 and 2: every use `impact` lists is a refusal that names the place, children and
// references of other registers among them; nothing is written.
func TestRemoveRefusesWithEveryPlaceImpactLists(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	rep := impactOf(t, root, "a.trm.alpha")
	rp := removeFrom(t, root, "a.trm.alpha")
	if len(rp.Refusals) != len(rep.Uses) || len(rep.Uses) < 4 {
		t.Fatalf("one refusal per use: %d refusals for %d uses", len(rp.Refusals), len(rep.Uses))
	}
	for _, u := range rep.Uses {
		wantRefused(t, rp, strings.Join([]string{string(u.Kind), u.Register, u.Entry, "field " + u.Field}, "  "))
	}
	wantRefused(t, rp, "parent  a  a.trm.beta#0002", "reference  b  b#1002", "member  a  a.col.methods#0004")
}

// Criterion 3: an entry without a use gets the tombstone, and only its line changes.
func TestRemoveWritesTheTombstoneOfAnUnusedEntry(t *testing.T) {
	lonely := `{"id": "0007", "kind": "term", "name": "Lonely", "status": "approved"}` + "\n"
	host := editHost(t, impactMap, "a/a.jsonl", func(a string) string { return a + lonely })
	rp := removeFrom(t, filepath.Join(host, "a"), "Lonely")
	wantTombstone(t, rp, "0007")
	want := strings.Replace(impactA+lonely, lonely, `{"id": "0007", "kind": "removed"}`+"\n", 1)
	if got := rp.Text(); got != want {
		t.Errorf("only the line of the entry changes:\n%s", got)
	}
}

// Criteria 5, 6 and 8: a leaf under a member term refuses until it leaves the tree; a register that
// merely reaches it through `subtree` does not block, one that shows it does.
func TestRemoveLeafUnderAMemberTermAndSubtreeReach(t *testing.T) {
	all := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	wantRefused(t, removeFrom(t, all, "a.trm.leaf"),
		"inherited  a  a.col.methods#0004  field members", "inherited  d  d.col.shows#3002  field members")

	outOfTree := func(mapped string) string {
		host := editHost(t, mapped, "a/a.jsonl", func(a string) string {
			return strings.Replace(a, `"members": ["0001"]`, `"members": []`, 1)
		})
		return filepath.Join(host, "a")
	}
	noD := strings.Replace(impactMap, "d = \"../../d.jsonl\"\n", "", 1)
	wantTombstone(t, removeFrom(t, outOfTree(noD), "a.trm.leaf"), "0003") // c reaches Leaf through subtree and does nothing
	wantRefused(t, removeFrom(t, outOfTree(impactMap), "a.trm.leaf"), "inherited  d  d.col.shows#3002  field members")

	// `set parents=` takes the leaf out of the tree; the host as it stands then lets it go
	root := filepath.Join(impactHost(t, noD, impactRoot), "a")
	set, err := OpenHost(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.PlanSet("a.trm.leaf", []string{"parents="}, nil).Apply(root); err != nil {
		t.Fatal(err)
	}
	wantTombstone(t, removeFrom(t, root, "a.trm.leaf"), "0003")
}

// Criteria 7 to 10: each way a dependent register uses an entry is named.
func TestRemoveNamesEachKindOfUse(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	wantRefused(t, removeFrom(t, root, "a.trm.gamma"), "pointer  b  b.trm.local#1001  field peer")
	wantRefused(t, removeFrom(t, root, "a.trm.beta"), "enum  b  b.trm.local#1001  field part", "reference  d  d#3001  field target")
	wantRefused(t, removeFrom(t, root, "a.col.methods"), "reference  b  b.col.methods#1003  field target", "block  a  docs/doc.md:3  field block")
}

// Criteria 11 to 15: an own reference goes when nothing in the own root runs through it.
func TestRemoveOwnReferencesAndCollections(t *testing.T) {
	spare := `{"id": "1013", "kind": "colref", "name": "Spare", "target": "a.col.methods#0004"}` + "\n"
	host := editHost(t, impactMap, "b/b.jsonl", func(b string) string { return b + spare })
	root := filepath.Join(host, "b")

	wantTombstone(t, removeFrom(t, root, "b#1005"), "1005")
	wantTombstone(t, removeFrom(t, root, "b.col.tagged"), "1012")
	wantTombstone(t, removeFrom(t, root, "b.col.spare"), "1013")
	wantRefused(t, removeFrom(t, root, "b#1002"), "parent  b  b.trm.local#1001", "member  b  b.col.mine#1006", "block  b  docs/d.md:1")
	wantRefused(t, removeFrom(t, root, "b.col.methods"), "member  b  b.col.wraps#1010")
	// an enumeration value on the foreign term needs the reference that makes the term visible ...
	wantRefused(t, removeFrom(t, root, "b#1007"), "enum  b  b.trm.local#1001  field part")

	// ... and not a reference whose term another reference shows as well: the value stays valid
	both := bWith(t, func(b string) string { return strings.Replace(b, betaRef, betaRef+subtreeRef, 1) })
	wantTombstone(t, removeFrom(t, both, "b#1011"), "1011")
}

// Criteria 16 and 17: a register the host does not map and the documents of other roots are named
// as not checked, and an entry without a listed use still goes.
func TestRemoveNamesWhatWasNotCheckedAndStillRemoves(t *testing.T) {
	noB := strings.Replace(impactMap, "b = \"../../b/b.jsonl\"\n", "", 1)
	rp := removeFrom(t, filepath.Join(impactHost(t, noB, impactRoot), "a"), "a.trm.gamma") // only b uses Gamma
	wantTombstone(t, rp, "0005")
	for _, want := range []string{"registers this host does not map", "documents of other roots"} {
		if !slices.ContainsFunc(rp.Report.NotChecked, func(n string) bool { return strings.HasPrefix(n, want) }) {
			t.Errorf("not checked lacks %q: %q", want, rp.Report.NotChecked)
		}
	}
	if got := string(mustJSON(t, rp.Obj())); !strings.Contains(got, `"impact": {"target"`) || !strings.Contains(got, `"not_checked": [`) {
		t.Errorf("the JSON plan carries the impact report: %s", got)
	}
}

// An ID of several registers is refused with every hit (criterion 22); an entry of another register
// is not removed from here; a removed entry is gone.
func TestRemoveRefusesAnAmbiguousIDAnAForeignEntryAndARemovedOne(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	set, err := OpenHost(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = set.PlanRemove(root, "0001")
	if f := okferr.As(err); err == nil || f.Code() != 2 || !strings.Contains(err.Error(), "a.trm.alpha#0001") || !strings.Contains(err.Error(), "b.trm.other#0001") {
		t.Errorf("an ambiguous ID lists every hit: %v", err)
	}
	wantRefused(t, removeFrom(t, filepath.Join(filepath.Dir(root), "b"), "a.trm.alpha"), "an entry of register a")
	lonely := `{"id": "0007", "kind": "removed"}` + "\n"
	host := editHost(t, impactMap, "a/a.jsonl", func(a string) string { return a + lonely })
	set, err = OpenHost(filepath.Join(host, "a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = set.PlanRemove(filepath.Join(host, "a"), "0007"); err == nil || okferr.As(err).Code() != 3 {
		t.Errorf("a removed entry is no entry: %v", err)
	}
}

// A pointer to a tombstone of another register is no stale handle: the ID names no entry any more.
func TestStaleHandlesPassOverATombstoneOfTheOrigin(t *testing.T) {
	host := editHost(t, impactMap, "a/a.jsonl", func(a string) string {
		return strings.Replace(a, `{"id": "0005", "kind": "term", "name": "Gamma", "status": "approved"}`, `{"id": "0005", "kind": "removed"}`, 1)
	})
	writeFile(t, filepath.Join(host, "b/.okf.toml"), "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\ninclude = [\"a\"]\n")
	set, err := OpenAll(filepath.Join(host, "b"))
	if err != nil {
		t.Fatal(err)
	}
	if stale, _ := set.StaleHandles(); len(stale) != 0 {
		t.Errorf("a pointer to a tombstone stays as written: %+v", stale)
	}
}

// A discouraged name finds the right entry, which is the one to keep: remove never follows it.
func TestRemoveNeverFollowsADiscouragedName(t *testing.T) {
	host := editHost(t, impactMap, "a/a.jsonl", func(a string) string {
		return a + `{"id": "0007", "kind": "term", "name": "Heir", "status": "approved", "avoid": ["Lonely"]}` + "\n"
	})
	wantRefused(t, removeFrom(t, filepath.Join(host, "a"), "Lonely"), `"Lonely" is a discouraged name of a.trm.heir#0007`)
}

// Criteria 7, 9, 10 with subtree reach: c reaches Beta through `subtree` and holds an enumeration
// value that names the leaf, so c uses the leaf.
func TestRemoveRefusesALeafThatASubtreeReachingRegisterUsesAsEnumValue(t *testing.T) {
	host := impactHost(t, impactMap, impactRoot)
	writeFile(t, filepath.Join(host, "c.jsonl"), impactC+`{"id": "2002", "kind": "term", "name": "Tagged", "status": "approved", "part": "a.trm.leaf#0003"}`+"\n")
	writeFile(t, filepath.Join(host, "c.schema.toml"), "[term.fields]\npart = { type = \"enum\", enum_from = \"a.trm.alpha#0001\" }\n")
	wantRefused(t, removeFrom(t, filepath.Join(host, "a"), "a.trm.leaf"), "enum  c  c.trm.tagged#2002  field part")
}
