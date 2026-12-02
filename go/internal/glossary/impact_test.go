package glossary

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

// The host of the impact tests. Register a owns Alpha > Beta > Leaf and the collection Methods
// (member Alpha). Register b depends on it: a term reference to Alpha, an own child of that
// reference, a collection reference to Methods, a pointer and an enumeration value on a, and an
// extension that draws an enumeration from Alpha. Register c reaches Beta through `subtree` and does
// nothing else with it; d reaches Beta the same way and shows it in a collection.
const (
	impactA = `{"id": "0001", "kind": "term", "name": "Alpha", "status": "approved"}
{"id": "0002", "kind": "term", "name": "Beta", "status": "approved", "parents": ["0001"]}
{"id": "0003", "kind": "term", "name": "Leaf", "status": "approved", "parents": ["0002"]}
{"id": "0004", "kind": "collection", "name": "Methods", "members": ["0001"]}
{"id": "0005", "kind": "term", "name": "Gamma", "status": "approved"}
{"id": "0006", "kind": "term", "name": "Hidden", "status": "draft", "parents": ["0001"]}
`
	impactB = `{"id": "1001", "kind": "term", "name": "Local", "status": "approved", "parents": ["1002"], "peer": "a.trm.gamma#0005", "part": "a.trm.beta#0002"}
{"id": "1002", "kind": "termref", "target": "a.trm.alpha#0001", "reach": "term"}
{"id": "1003", "kind": "colref", "name": "Methods", "target": "a.col.methods#0004"}
{"id": "1004", "kind": "term", "name": "OwnKid", "status": "approved", "parents": ["1002"]}
{"id": "1005", "kind": "termref", "target": "zed.trm.far#9999", "reach": "term"}
{"id": "1006", "kind": "collection", "name": "Mine", "members": ["1002"]}
{"id": "1007", "kind": "termref", "target": "a.trm.beta#0002", "reach": "term"}
{"id": "1009", "kind": "collection", "name": "Outer", "members": ["1006"]}
{"id": "1010", "kind": "collection", "name": "Wraps", "members": ["1003"]}
{"id": "1012", "kind": "collection", "name": "Tagged", "members": [], "cpart": "a.trm.beta#0002"}
{"id": "0001", "kind": "term", "name": "Other", "status": "approved"}
`
	impactBSchema = `[term.fields]
peer = { type = "pointer", scope = "foreign", target_kind = ["term"] }
part = { type = "enum", enum_from = "a.trm.alpha#0001" }
[collection.fields]
cpart = { type = "enum", enum_from = "a.trm.alpha#0001" }
`
	impactC = `{"id": "2001", "kind": "termref", "target": "a.trm.beta#0002", "reach": "subtree"}` + "\n"
	impactD = `{"id": "3001", "kind": "termref", "target": "a.trm.beta#0002", "reach": "subtree"}
{"id": "3002", "kind": "collection", "name": "Shows", "members": ["3001"]}
`
	impactBDoc = "<!-- okf:glossary b.col.mine -->\n- x\n<!-- /okf:glossary -->\n<!-- okf:glossary b.col.methods -->\n- x\n<!-- /okf:glossary -->\n"
	impactDoc  = "# Doc\n\n<!-- okf:glossary a.col.methods -->\n- stale\n<!-- /okf:glossary -->\n"
)

func impactHost(t *testing.T, mapped string, rootToml string) string {
	t.Helper()
	files := map[string]string{
		"a/.okf.toml":      rootToml,
		"a/a.jsonl":        impactA,
		"a/docs/doc.md":    impactDoc,
		"b/.okf.toml":      "[register]\nscope = \"b\"\nfile = \"b.jsonl\"\n",
		"b/b.jsonl":        impactB,
		"b/b.schema.toml":  impactBSchema,
		"b/docs/d.md":      impactBDoc,
		"c.jsonl":          impactC,
		"d.jsonl":          impactD,
		"kc/.okf.toml":     "[published]\na = \"a.jsonl\"\nb = \"b.jsonl\"\n",
		"kc/a.jsonl":       impactA,
		"kc/b.jsonl":       impactB,
		"kc/b.schema.toml": impactBSchema,
	}
	return acrossHost(t, mapped, files)
}

const impactMap = "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b/b.jsonl\"\nc = \"../../c.jsonl\"\nd = \"../../d.jsonl\"\n"
const impactRoot = "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\n"

// shown renders the uses as `kind register entry field [route]`.
func shown(rep *ImpactReport) []string {
	var out []string
	for _, u := range rep.Uses {
		line := strings.Join([]string{string(u.Kind), u.Register, u.Entry, u.Field}, " ")
		if u.Route != "" {
			line += " | " + u.Route
		}
		if u.Via != "" {
			line += " @" + u.Via
		}
		out = append(out, line)
	}
	return out
}

func impactOf(t *testing.T, root, query string) *ImpactReport {
	t.Helper()
	rep, err := Impact(root, query)
	if err != nil {
		t.Fatalf("impact %s: %v", query, err)
	}
	return rep
}

func wantUses(t *testing.T, rep *ImpactReport, want ...string) {
	t.Helper()
	got := shown(rep)
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("missing use %q in:\n  %s", w, strings.Join(got, "\n  "))
		}
	}
}

func noUse(t *testing.T, rep *ImpactReport, register string) {
	t.Helper()
	for _, u := range rep.Uses {
		if u.Register == register {
			t.Errorf("register %s uses the entry but only reaches it: %+v", register, u)
		}
	}
}

// Criteria 1, 2, 4: parents, members, references, pointers, enumeration values and origins,
// blocks, in registers the root does not include (the host maps them).
func TestImpactListsEveryUseOnTheHost(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	alpha := impactOf(t, root, "a.trm.alpha")
	wantUses(t, alpha,
		"member a a.col.methods#0004 members",
		"parent a a.trm.beta#0002 parents",
		"reference b b#1002 target",
		"parent b b.trm.local#1001 parents | through term reference b#1002 @b#1002",
		"parent b b.trm.ownkid#1004 parents | through term reference b#1002 @b#1002",
		"enum_from b b.schema.toml part",
		"block a docs/doc.md:3 block | shown by collection a.col.methods#0004",
	)
	gamma := impactOf(t, root, "a.trm.gamma")
	wantUses(t, gamma, "pointer b b.trm.local#1001 peer")
	beta := impactOf(t, root, "a.trm.beta")
	wantUses(t, beta, "enum b b.trm.local#1001 part")
	methods := impactOf(t, root, "a.col.methods")
	wantUses(t, methods, "reference b b.col.methods#1003 target", "block a docs/doc.md:3 block | shown by collection a.col.methods#0004",
		// a collection that holds a collection reference, with the reference as Via
		"member b b.col.wraps#1010 members | through collection reference b.col.methods#1003 @b#1003")
}

// The root of a dependent register sees a block on a collection reference as a use of its origin.
func TestImpactFindsABlockOnACollectionReference(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "b")
	wantUses(t, impactOf(t, root, "a.col.methods"), "block b docs/d.md:4 block | shown by collection b.col.methods#1003 @b#1003")
}

// A name that fits the own collection reference and the collection it points at is one entry; a
// name of a foreign term the root does not reference finds it all the same (available, not R2's view).
func TestImpactResolvesNamesAsTheDependentRootSeesThem(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "b")
	rep := impactOf(t, root, "Methods")
	if rep.Target.Scope != "a" || rep.Target.Record.Kind != KindCollection {
		t.Errorf("the target is the collection of a, got %+v", rep.Target)
	}
	if rep, err := Impact(root, "Gamma"); err != nil || rep.Target.Scope != "a" {
		t.Errorf("impact asks about every available entry: the name of a term b does not reference finds it: %v", err)
	}
}

// The target of a term reference gets the uses of its origin that run through it, each with Via.
func TestImpactOfATermReferenceListsWhatRunsThroughIt(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "b")
	mine := impactOf(t, root, "b#1002")
	wantUses(t, mine,
		"member b b.col.mine#1006 members",
		"parent b b.trm.local#1001 parents",
		"block b docs/d.md:1 block | shown by collection b.col.mine#1006 @b#1002",
		"inherited b b.col.outer#1009 members | through collection b.col.mine#1006 @b#1002",
	)
	for _, u := range mine.Uses {
		if u.Entry == "b.col.methods#1003" {
			t.Errorf("the collection reference shows Alpha without reference 1002: %+v", u)
		}
	}
	beta := impactOf(t, root, "b#1007")
	wantUses(t, beta, "enum b b.trm.local#1001 part | visible only through term reference b#1007 @b#1007")
	if got := impactOf(t, root, "b#1002"); slices.ContainsFunc(got.Uses, func(u Use) bool { return u.Kind == UseEnum }) {
		t.Errorf("the enumeration value runs through 1007, not 1002: %v", shown(got))
	}
}

// Criterion 3: inherited membership with its route, from every register's view.
func TestImpactNamesTheRouteOfInheritedMembership(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	leaf := impactOf(t, root, "a.trm.leaf")
	wantUses(t, leaf,
		"inherited a a.col.methods#0004 members | descendant of a.trm.alpha#0001",
		"inherited b b.col.methods#1003 target | member of the origin collection a.col.methods @b#1003",
		"inherited d d.col.shows#3002 members | through term reference d#3001 to a.trm.beta#0002 (reach subtree) @d#3001",
		// a collection that holds a collection reference: the nested route carries the reference
		"inherited b b.col.wraps#1010 members | through collection reference b.col.methods#1003: member of the origin collection a.col.methods @b#1003",
	)
	kid := impactOf(t, root, "b.trm.ownkid")
	wantUses(t, kid, "inherited b b.col.methods#1003 target | own child of a.trm.alpha#0001, reached by the origin collection a.col.methods @b#1003")
}

// Criteria 8 and 9: reach through `subtree` is no use; what the register does with the term is.
func TestImpactCountsSubtreeReachOnlyWhereTheRegisterUsesTheTerm(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	leaf := impactOf(t, root, "a.trm.leaf")
	noUse(t, leaf, "c")
	var d []Use
	for _, u := range leaf.Uses {
		if u.Register == "d" {
			d = append(d, u)
		}
	}
	if len(d) != 1 || d[0].Kind != UseInherited {
		t.Errorf("d shows the leaf in a collection: one inherited use, got %+v", d)
	}
	beta := impactOf(t, root, "a.trm.beta")
	wantUses(t, beta, "reference c c#2001 target", "reference d d#3001 target") // the reference itself points at Beta
}

// A foreign draft is no member where it is invisible (R5, D62): the draft Hidden of a is shown by
// no collection of b, but the owner sees its own term in its own collection.
func TestImpactListsNoMembershipWhereTheTermIsAForeignDraft(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	hidden := impactOf(t, root, "a.trm.hidden")
	wantUses(t, hidden, "inherited a a.col.methods#0004 members | descendant of a.trm.alpha#0001")
	noUse(t, hidden, "b")
}

// Criteria 5 and 6: the last item names the documents of other roots; a register the host does not
// map, or maps to a missing file, is named too, and so is a register a held one points at.
func TestImpactNamesWhatWasNotChecked(t *testing.T) {
	toml := impactRoot + "include = [\"b\", \"ghost\"]\n"
	rep := impactOf(t, filepath.Join(impactHost(t, impactMap, toml), "a"), "a.trm.alpha")
	for _, want := range []string{
		"register 'ghost': no entry in okf.config.toml",
		"register 'zed': no entry in okf.config.toml",
		"documents of other roots: only the documents of this root are scanned",
	} {
		if !slices.Contains(rep.NotChecked, want) {
			t.Errorf("not checked lacks %q: %q", want, rep.NotChecked)
		}
	}
	if last := rep.NotChecked[len(rep.NotChecked)-1]; !strings.HasPrefix(last, "documents of other roots") {
		t.Errorf("the documents come last, got %q", last)
	}

	// removing the mapping of b: b is not read, its uses are gone, and it is named
	noB := strings.Replace(impactMap, "b = \"../../b/b.jsonl\"\n", "", 1)
	rep = impactOf(t, filepath.Join(impactHost(t, noB, toml), "a"), "a.trm.alpha")
	if !slices.Contains(rep.NotChecked, "register 'b': no entry in okf.config.toml") {
		t.Errorf("a register without mapping is not checked: %q", rep.NotChecked)
	}
	noUse(t, rep, "b")
}

// A block that needs a register the host lacks cannot be judged: it is named, not guessed.
func TestImpactNamesABlockThatNeedsAMissingRegister(t *testing.T) {
	noB := strings.Replace(impactMap, "b = \"../../b/b.jsonl\"\n", "", 1)
	host := impactHost(t, noB, impactRoot+"include = [\"b\"]\n")
	root := filepath.Join(host, "a")
	writeFile(t, filepath.Join(root, "a.jsonl"), impactA+`{"id": "0007", "kind": "term", "name": "Viaref", "status": "approved", "parents": ["0008"]}
{"id": "0008", "kind": "termref", "target": "b.trm.other#0001", "reach": "term"}
{"id": "0009", "kind": "collection", "name": "Foreign", "members": ["0008"]}
`)
	writeFile(t, filepath.Join(root, "docs/foreign.md"), "<!-- okf:glossary a.col.foreign -->\n<!-- /okf:glossary -->\n")
	rep := impactOf(t, root, "a.trm.gamma")
	found := false
	for _, n := range rep.NotChecked {
		found = found || strings.Contains(n, "docs/foreign.md:1: block a.col.foreign needs register 'b'")
	}
	if !found {
		t.Errorf("the block that needs b is not named: %q", rep.NotChecked)
	}
}

// Criterion 7: at a KC root the published registers count and the host mapping does not.
func TestImpactAtAKCRootCoversThePublishedRegisters(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "kc")
	rep := impactOf(t, root, "a.trm.alpha")
	wantUses(t, rep, "reference b b#1002 target", "member a a.col.methods#0004 members", "enum_from b b.schema.toml part")
	for _, u := range impactOf(t, root, "a.trm.beta").Uses {
		if u.Register == "c" || u.Register == "d" {
			t.Errorf("a register that is not published was read: %+v", u)
		}
	}
	if !slices.Contains(rep.NotChecked, "documents of this root: no register declared, so no block is resolved") {
		t.Errorf("a KC root without a register of its own resolves no block: %q", rep.NotChecked)
	}
	if last := rep.NotChecked[len(rep.NotChecked)-1]; !strings.HasPrefix(last, "documents of other roots") {
		t.Errorf("documents of other roots are named at a KC root too: %q", rep.NotChecked)
	}
}

// Criterion 11: an ID that several registers hold is refused and every hit is listed.
func TestImpactRefusesAnAmbiguousID(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	_, err := Impact(root, "0001")
	if err == nil {
		t.Fatal("0001 names a term of a and a term of b")
	}
	for _, hit := range []string{"a.trm.alpha#0001", "b.trm.other#0001"} {
		if !strings.Contains(err.Error(), hit) {
			t.Errorf("the refusal lists every hit, lacks %s: %v", hit, err)
		}
	}
	if _, err := Impact(root, "a.trm.alpha#0001"); err != nil {
		t.Errorf("a pointer names one entry: %v", err)
	}
}

// The report is the integration point of the write verbs: the JSON form carries the target, the
// uses with their five fields, and the not-checked list.
func TestImpactReportObj(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	rep := impactOf(t, root, "a.trm.gamma")
	got := string(mustJSON(t, rep.Obj()))
	for _, want := range []string{`"target": {"handle": "a.trm.gamma", "id": "0005", "scope": "a", "kind": "term"}`,
		`{"register": "b", "field": "peer", "entry": "b.trm.local#1001", "kind": "pointer", "route": "", "via": ""}`, `"not_checked": [`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	out, err := pyjson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A foreign extension that is not valid TOML types no field: its uses cannot be found, so the
// register's extension is named as not checked (criterion 5).
func TestImpactNamesAFaultyForeignExtension(t *testing.T) {
	host := impactHost(t, impactMap, impactRoot)
	writeFile(t, filepath.Join(host, "b/b.schema.toml"), "[term.fields\npart = {")
	rep := impactOf(t, filepath.Join(host, "a"), "a.trm.alpha")
	if !slices.Contains(rep.NotChecked, "extension b.schema.toml of register 'b': faulty, its fields were not checked") {
		t.Errorf("the faulty extension is not named: %q", rep.NotChecked)
	}
	if slices.ContainsFunc(rep.Uses, func(u Use) bool { return u.Kind == UseEnumOrigin }) {
		t.Errorf("a field of a faulty extension was found: %v", shown(rep))
	}
}

// An extension the host cannot read does not hide the register: it is read with the core schema,
// and the note and the not-checked list name the extension.
func TestAnUnreadableForeignExtensionKeepsTheRegister(t *testing.T) {
	host := impactHost(t, impactMap, impactRoot)
	ext := filepath.Join(host, "b/b.schema.toml")
	if err := os.Remove(ext); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(ext, 0o755); err != nil {
		t.Fatal(err)
	}
	set, err := OpenHost(filepath.Join(host, "a"))
	if err != nil || set.register("b") == nil {
		t.Fatalf("b stays in the set: %v", err)
	}
	if !slices.ContainsFunc(set.Notes, func(n string) bool {
		return strings.HasPrefix(n, "register 'b': extension ") && strings.Contains(n, "b.schema.toml")
	}) {
		t.Errorf("a note names the extension: %q", set.Notes)
	}
	if !slices.ContainsFunc(set.Notes, func(n string) bool {
		return strings.HasPrefix(n, "register 'b': extension b.schema.toml cannot be read (is a directory): ") && !strings.Contains(n, host)
	}) {
		t.Errorf("the note names the file relative and the cause only: %q", set.Notes)
	}
	rep := impactOf(t, filepath.Join(host, "a"), "a.trm.alpha")
	wantUses(t, rep, "reference b b#1002 target")
	if !slices.ContainsFunc(rep.NotChecked, func(n string) bool { return strings.HasPrefix(n, "register 'b': extension ") }) {
		t.Errorf("not checked lacks the extension: %q", rep.NotChecked)
	}
}

// An enumeration field whose origin register the host lacks cannot be judged: that register is named.
func TestImpactNamesTheOriginRegisterOfAnEnumerationItCannotRead(t *testing.T) {
	host := impactHost(t, impactMap, impactRoot)
	writeFile(t, filepath.Join(host, "b/b.schema.toml"), impactBSchema+"far = { type = \"enum\", enum_from = \"nowhere.trm.x#1111\" }\n")
	rep := impactOf(t, filepath.Join(host, "a"), "a.trm.alpha")
	if !slices.Contains(rep.NotChecked, "register 'nowhere': no entry in okf.config.toml") {
		t.Errorf("the origin register is not named: %q", rep.NotChecked)
	}
}

// A collection enum field and a term enum field of one name are two fields.
func TestImpactKeepsTermAndCollectionEnumFieldsApart(t *testing.T) {
	host := impactHost(t, impactMap, impactRoot)
	writeFile(t, filepath.Join(host, "b/b.schema.toml"), impactBSchema+"part = { type = \"enum\", enum_from = \"a.trm.gamma#0005\" }\n")
	rep := impactOf(t, filepath.Join(host, "a"), "a.trm.gamma")
	wantUses(t, rep, "enum_from b b.schema.toml part")
}

// An ambiguous ID carries its hits in the error result, for --json.
func TestImpactAmbiguityCarriesTheHits(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	_, err := Impact(root, "0001")
	var failure *okferr.Error
	if !errors.As(err, &failure) || failure.Kind != okferr.InvalidInput {
		t.Fatalf("an invalid-input error, got %v", err)
	}
	if got := string(mustJSON(t, failure.Result)); !strings.Contains(got, `"handle": "a.trm.alpha"`) || !strings.Contains(got, `"handle": "b.trm.other"`) {
		t.Errorf("the result lists the hits: %s", got)
	}
}

// Via names the reference that the route names, also where the route is a nested collection or a
// block.
func TestImpactViaRunsThroughNestedCollections(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "b")
	alpha := impactOf(t, root, "a.trm.alpha")
	wantUses(t, alpha,
		"inherited b b.col.outer#1009 members | through collection b.col.mine#1006 @b#1002",
		"block b docs/d.md:1 block | shown by collection b.col.mine#1006 @b#1002",
	)
}

// The reference target lists what runs through it once, and not what the collection reference
// shows without it.
func TestImpactOfATermReferenceNamesEachUseOnceAndOnlyThroughIt(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "b")
	rep := impactOf(t, root, "b#1002")
	count := map[string]int{}
	for _, u := range rep.Uses {
		count[u.Entry]++
		if u.Entry == "docs/d.md:4" {
			t.Errorf("the block on the collection reference shows Alpha without 1002: %+v", u)
		}
	}
	if count["b.col.mine#1006"] != 1 {
		t.Errorf("mine holds 1002 as member and is listed once, got %d: %v", count["b.col.mine#1006"], shown(rep))
	}
}

// bWith rewrites the register of b and returns the root of b.
func bWith(t *testing.T, edit func(string) string) string {
	t.Helper()
	host := impactHost(t, impactMap, impactRoot)
	path := filepath.Join(host, "b/b.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, edit(string(data)))
	return filepath.Join(host, "b")
}

const subtreeRef = `{"id": "1011", "kind": "termref", "target": "a.trm.alpha#0001", "reach": "subtree"}` + "\n"
const betaRef = `{"id": "1007", "kind": "termref", "target": "a.trm.beta#0002", "reach": "term"}` + "\n"

// An enumeration value on a child that only a subtree reference reaches is visible through that
// reference; with a second reference that also shows it the value stays valid, so neither is
// the one that makes it visible; a value that is no value anyway runs through no reference.
func TestImpactOfAReferenceListsEnumerationValuesItMakesVisible(t *testing.T) {
	onlySubtree := bWith(t, func(b string) string { return strings.Replace(b, betaRef, subtreeRef, 1) })
	wantUses(t, impactOf(t, onlySubtree, "b#1011"),
		"enum b b.trm.local#1001 part | visible only through term reference b#1011 @b#1011",
		"enum b b.col.tagged#1012 cpart | visible only through term reference b#1011 @b#1011")

	both := bWith(t, func(b string) string { return strings.Replace(b, betaRef, betaRef+subtreeRef, 1) })
	for _, ref := range []string{"b#1011", "b#1007"} {
		if got := impactOf(t, both, ref); slices.ContainsFunc(got.Uses, func(u Use) bool { return u.Kind == UseEnum && u.Via != "" }) {
			t.Errorf("the value stays valid without %s: %v", ref, shown(got))
		}
	}

	none := bWith(t, func(b string) string { return strings.Replace(b, betaRef, "", 1) })
	if got := impactOf(t, none, "b#1002"); slices.ContainsFunc(got.Uses, func(u Use) bool { return u.Kind == UseEnum }) {
		t.Errorf("Beta is not visible in b: the value is no value and no reference makes it one: %v", shown(got))
	}
}

// A hit of another set (OpenAll's) is refused, not answered with an empty report.
func TestImpactRefusesAHitOfAnotherSet(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	host, err := OpenHost(root)
	if err != nil {
		t.Fatal(err)
	}
	other, err := OpenHost(root)
	if err != nil {
		t.Fatal(err)
	}
	hit, _, err := other.ImpactTarget("a.trm.alpha")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.Impact(root, hit); err == nil {
		t.Error("a hit of another set must be refused")
	}
	own, _, _ := host.ImpactTarget("a.trm.alpha")
	if rep, err := host.Impact(root, own); err != nil || len(rep.Uses) == 0 {
		t.Errorf("its own hit answers: %v", err)
	}
	first, _ := host.Impact(root, own)
	if again, err := host.Impact(root, own); err != nil || !slices.Equal(shown(again), shown(first)) || !slices.Equal(again.NotChecked, first.NotChecked) {
		t.Errorf("a second call on the same set answers alike: %v", err)
	}
	if _, err := host.Impact(root, Hit{}); err == nil {
		t.Error("a zero hit is refused, not a panic")
	}
	forged := own
	forged.Record = &Record{ID: own.Record.ID, Kind: own.Record.Kind, Name: own.Record.Name}
	if _, err := host.Impact(root, forged); err == nil {
		t.Error("a record the register does not hold is refused")
	}
}

// A register OpenAll skipped is named once, not again by the mapped-register step.
func TestImpactNamesASkippedRegisterOnce(t *testing.T) {
	mapped := impactMap + "ghost = \"../../gone.jsonl\"\n"
	root := filepath.Join(impactHost(t, mapped, impactRoot+"include = [\"ghost\"]\n"), "a")
	set, err := OpenHost(root)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, note := range set.Notes {
		if strings.HasPrefix(note, "skip register 'ghost':") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("one note for ghost, got %d: %q", n, set.Notes)
	}
}

// A nesting of collections that was written as a cycle ends, and the route still finds the member
// that shows the term with the reference it runs through.
func TestImpactRouteSurvivesACycleOfCollections(t *testing.T) {
	root := bWith(t, func(b string) string {
		b = strings.Replace(b, `"name": "Mine", "members": ["1002"]`, `"name": "Mine", "members": ["1013", "1002"]`, 1)
		return b + `{"id": "1013", "kind": "collection", "name": "Loop", "members": ["1006"]}` + "\n"
	})
	rep := impactOf(t, root, "a.trm.alpha")
	wantUses(t, rep,
		"inherited b b.col.outer#1009 members | through collection b.col.mine#1006 @b#1002",
		"block b docs/d.md:1 block | shown by collection b.col.mine#1006 @b#1002")
}

// An enumeration field of the same name on terms and collections is counted once per record kind.
func TestImpactOfAReferenceCountsASameNamedEnumFieldPerKind(t *testing.T) {
	host := impactHost(t, impactMap, impactRoot)
	writeFile(t, filepath.Join(host, "b/b.schema.toml"), strings.Replace(impactBSchema, "cpart", "part", 1))
	path := filepath.Join(host, "b/b.jsonl")
	data, _ := os.ReadFile(path)
	writeFile(t, path, strings.Replace(string(data), `"cpart"`, `"part"`, 1))
	n := 0
	for _, u := range impactOf(t, filepath.Join(host, "b"), "b#1007").Uses {
		if u.Kind == UseEnum && u.Field == "part" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("the term and the collection each hold one value, got %d uses", n)
	}
}
