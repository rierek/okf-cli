package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
{"id": "0001", "kind": "term", "name": "Other", "status": "approved"}
`
	impactBSchema = `[term.fields]
peer = { type = "pointer", scope = "foreign", target_kind = ["term"] }
part = { type = "enum", enum_from = "a.trm.alpha#0001" }
`
	impactC = `{"id": "2001", "kind": "termref", "target": "a.trm.beta#0002", "reach": "subtree"}` + "\n"
	impactD = `{"id": "3001", "kind": "termref", "target": "a.trm.beta#0002", "reach": "subtree"}
{"id": "3002", "kind": "collection", "name": "Shows", "members": ["3001"]}
`
	impactDoc = "# Doc\n\n<!-- okf:glossary a.col.methods -->\n- stale\n<!-- /okf:glossary -->\n"
)

func impactHost(t *testing.T, mapped string, rootToml string) string {
	t.Helper()
	files := map[string]string{
		"a/.okf.toml":      rootToml,
		"a/a.jsonl":        impactA,
		"a/docs/doc.md":    impactDoc,
		"b.jsonl":          impactB,
		"b.schema.toml":    impactBSchema,
		"c.jsonl":          impactC,
		"d.jsonl":          impactD,
		"kc/.okf.toml":     "[published]\na = \"a.jsonl\"\nb = \"b.jsonl\"\n",
		"kc/a.jsonl":       impactA,
		"kc/b.jsonl":       impactB,
		"kc/b.schema.toml": impactBSchema,
	}
	return acrossHost(t, mapped, files)
}

const impactMap = "[registers]\na = \"../../a/a.jsonl\"\nb = \"../../b.jsonl\"\nc = \"../../c.jsonl\"\nd = \"../../d.jsonl\"\n"
const impactRoot = "[register]\nscope = \"a\"\nfile = \"a.jsonl\"\n"

// shown renders the uses as `kind register entry field [route]`.
func shown(rep *ImpactReport) []string {
	var out []string
	for _, u := range rep.Uses {
		line := strings.Join([]string{string(u.Kind), u.Register, u.Entry, u.Field}, " ")
		if u.Route != "" {
			line += " | " + u.Route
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
		"parent b b.trm.local#1001 parents | through term reference b#1002",
		"parent b b.trm.ownkid#1004 parents | through term reference b#1002",
		"enum_from b b.schema.toml part",
		"block a docs/doc.md:3 block | shown by collection a.col.methods#0004",
	)
	gamma := impactOf(t, root, "a.trm.gamma")
	wantUses(t, gamma, "pointer b b.trm.local#1001 peer")
	beta := impactOf(t, root, "a.trm.beta")
	wantUses(t, beta, "enum b b.trm.local#1001 part")
	methods := impactOf(t, root, "a.col.methods")
	wantUses(t, methods, "reference b b.col.methods#1003 target", "block a docs/doc.md:3 block | shown by collection a.col.methods#0004")
}

// Criterion 3: inherited membership with its route, from every register's view.
func TestImpactNamesTheRouteOfInheritedMembership(t *testing.T) {
	root := filepath.Join(impactHost(t, impactMap, impactRoot), "a")
	leaf := impactOf(t, root, "a.trm.leaf")
	wantUses(t, leaf,
		"inherited a a.col.methods#0004 members | descendant of a.trm.alpha#0001",
		"inherited b b.col.methods#1003 members | member of the origin collection a.col.methods",
		"inherited d d.col.shows#3002 members | through term reference d#3001 to a.trm.beta#0002 (reach subtree)",
	)
	kid := impactOf(t, root, "b.trm.ownkid")
	wantUses(t, kid, "inherited b b.col.methods#1003 members | own child of a.trm.alpha#0001, reached by the origin collection a.col.methods")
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
	noB := strings.Replace(impactMap, "b = \"../../b.jsonl\"\n", "", 1)
	rep = impactOf(t, filepath.Join(impactHost(t, noB, toml), "a"), "a.trm.alpha")
	if !slices.Contains(rep.NotChecked, "register 'b': no entry in okf.config.toml") {
		t.Errorf("a register without mapping is not checked: %q", rep.NotChecked)
	}
	noUse(t, rep, "b")
}

// A block that needs a register the host lacks cannot be judged: it is named, not guessed.
func TestImpactNamesABlockThatNeedsAMissingRegister(t *testing.T) {
	noB := strings.Replace(impactMap, "b = \"../../b.jsonl\"\n", "", 1)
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
	for _, u := range rep.Uses {
		if u.Register == "c" || u.Register == "d" {
			t.Errorf("a register that is not published was read: %+v", u)
		}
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
		`{"register": "b", "field": "peer", "entry": "b.trm.local#1001", "kind": "pointer", "route": ""}`, `"not_checked": [`} {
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
