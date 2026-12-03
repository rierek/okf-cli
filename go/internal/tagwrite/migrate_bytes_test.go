package tagwrite_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/linkscan"
)

// I-18: a full migrate run changes no byte outside its planned edits. The assertions below map every
// changed line of a migrated file to what a step may touch: a link destination of the body, a line of
// a patched top-level key of the frontmatter, or the whole frontmatter block of a reserved file.

// preserved is one file of the byte-preservation fixture: its text and what the run may change.
type preserved struct {
	text string
	keys []string // the top-level keys whose lines a step may patch
	// changed says the run must change the file (so the test cannot pass by migrating nothing).
	changed bool
	// reserved says the run removes the frontmatter block.
	reserved bool
}

const (
	bomText = "\ufeff"
	tsBlock = "timestamp: 2026-01-01  # kept as comment of the key\n"
)

func bytesFixture() map[string]preserved {
	return map[string]preserved{
		"b/crlf.md": {"---\r\ntype: Note\r\nstatus: obsolete  # old\r\ntags: a, b\r\n---\r\nSee [x](/b/target.md) and [y](/sib/s.md \"Title\").\r\nlast line\r\n",
			[]string{"status", "tags"}, true, false},
		"b/bom.md":           {bomText + "---\ntype: Note\nstatus: obsolete\n---\n[x](/b/target.md) é\n", nil, true, false},
		"b/nofinal.md":       {"---\ntype: Note\nstatus: active\n---\n[x](/b/target.md)", []string{"status"}, true, false},
		"b/nofinal-block.md": {"---\ntype: Note\nstatus: obsolete\n---", []string{"status"}, true, false},
		"b/comments.md": {"---\n# header comment\ntype: Note   # inline\nstatus: 'obsolete'   # quoted\ntitle: \"Quoted: yes\"\ndescription: >-\n  folded\n  text\n" +
			"tags:\n  - a   # first\n  - b\nextra: [1,  2]\nflow: {a: 1,   b: 2}\n---\nBody [x](/b/target.md)\n", []string{"status"}, true, false},
		"b/flow-tags.md": {"---\ntype: Note\ntags:   a,  b , c\nother: 'x'\n---\nBody\n", []string{"tags"}, true, false},
		"b/links.md": {"---\ntype: Note\n---\n[u](/b/ümlaut.md) [s](</b/my note.md>) [e](/b/my%20note.md \"T\") [t](/sib/s.md 'single') [a](/b/target.md#h)\n" +
			"`[c](/b/target.md)` <!-- [d](/b/target.md) -->\n```\n[f](/b/target.md)\n```\n[rel](target.md) [web](https://x.org/b/a.md) [[wiki]]\n\n[ref]: /b/target.md \"Def\"\n", nil, true, false},
		"b/ts.md":         {"---\ntype: Note\ntimestamp: 2026-01-01  # c\ngenerated: {by: human:x, at: 2026-02-01T00:00:00Z}\nz: 1\n---\nx\n", []string{"timestamp"}, true, false},
		"b/ts-actor.md":   {"---\r\ntype: Note\r\ntimestamp: 2026-01-01\r\nz: \"1\"\r\n---\r\nx\r\n", []string{"timestamp", "generated"}, true, false},
		"b/dir/paths.md":  {"---\ntype: Note\nsuperseded_by: sub/c.md   # bare\nsources:\n  - resource: sub/c.md\n  - resource: prose here\n---\nx\n", []string{"superseded_by", "sources"}, true, false},
		"b/sub/c.md":      {"---\ntype: Note\n---\nx\n", nil, false, false},
		"b/target.md":     {"---\ntype: Note\n---\nx\n", nil, false, false},
		"b/ümlaut.md":     {"---\ntype: Note\n---\nx\n", nil, false, false},
		"b/my note.md":    {"---\ntype: Note\n---\nx\n", nil, false, false},
		"b/sub/index.md":  {"---\nokf_version: \"0.2\"\n---\n# Sub\n", nil, true, true},
		"b/sub2/index.md": {"---\r\n---\r\n# Sub two\r\n", nil, true, true},
		"b/log.md":        {"---\n---\nentries [x](/b/target.md)\n", nil, true, true},
		"b/index.md":      {"---\r\nokf_version: \"0.2\"  # keep\r\ndescription: d\r\n---\r\n# B\r\n", []string{"okf_version"}, true, false},
		"sib/index.md":    {"---\nokf_version: \"0.3\"\n---\n", nil, false, false},
		"sib/s.md":        {"---\ntype: Note\n---\nx\n", nil, false, false},
	}
}

var bareKey = regexp.MustCompile(`^[^\s#\-][^:]*:`)

// owner is the top-level key whose lines include line i of a frontmatter block ("" before the first key).
func owner(lines []string, i int) string {
	for ; i >= 0; i-- {
		if bareKey.MatchString(lines[i]) {
			key, _, _ := strings.Cut(lines[i], ":")
			return strings.Trim(strings.TrimSpace(key), `"'`)
		}
	}
	return ""
}

// lineDiff is the lines removed from old and added in now, as indexes, by the longest common subsequence.
func lineDiff(old, now []string) (removed, added []int) {
	lcs := make([][]int, len(old)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(now)+1)
	}
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(now) - 1; j >= 0; j-- {
			if old[i] == now[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(old) || j < len(now) {
		switch {
		case i < len(old) && j < len(now) && old[i] == now[j]:
			i, j = i+1, j+1
		case j < len(now) && (i == len(old) || lcs[i][j+1] >= lcs[i+1][j]):
			added, j = append(added, j), j+1
		default:
			removed, i = append(removed, i), i+1
		}
	}
	return removed, added
}

// maskTargets is a markdown body with the destination of every link replaced, so two bodies that differ
// in link destinations only are equal.
func maskTargets(body string) string {
	var b strings.Builder
	last := 0
	for _, l := range linkscan.MdLinks(body) {
		b.WriteString(body[last:l.Start])
		b.WriteString("\x00")
		last = l.End
	}
	return b.String() + body[last:]
}

func eolOf(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// bareLF is the count of `\n` without a `\r` before it.
func bareLF(text string) int {
	return strings.Count(text, "\n") - strings.Count(text, "\r\n")
}

// assertConfined fails when now differs from old outside what a step may change.
func assertConfined(t *testing.T, name, old, now string, keys []string, reserved bool) {
	t.Helper()
	for _, problem := range confinement(name, old, now, keys, reserved) {
		t.Error(problem)
	}
}

// pureComment is a blank line or a line of nothing but a comment: no step edits one.
func pureComment(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "" || strings.HasPrefix(trimmed, "#")
}

// confinement is what differs between old and now beyond what a step may change.
func confinement(name, old, now string, keys []string, reserved bool) (problems []string) {
	errorf := func(format string, args ...any) { problems = append(problems, name+": "+fmt.Sprintf(format, args...)) }
	if old == now {
		return nil
	}
	if strings.HasPrefix(old, bomText) != strings.HasPrefix(now, bomText) {
		errorf("the BOM changed")
	}
	if reserved {
		// the block and the line break behind its closing delimiter go; the rest differs in link destinations only
		head := frontmatter.Read(old).Head
		rest, ok := strings.CutPrefix(old, head)
		old = strings.TrimPrefix(strings.TrimPrefix(rest, "\r"), "\n")
		if !ok || head == "" || maskTargets(old) != maskTargets(now) {
			errorf("more than the frontmatter block was removed:\n%q\n%q", old, now)
		}
		return problems
	}
	if (bareLF(old) == 0) != (bareLF(now) == 0) && strings.Contains(old, "\r\n") {
		errorf("line endings changed: %q -> %q", old, now)
	}
	if !strings.Contains(old, "\r") && strings.Contains(now, "\r") {
		errorf("a CR appeared")
	}
	if strings.HasSuffix(old, "\n") != strings.HasSuffix(now, "\n") {
		errorf("the final newline changed")
	}
	oldDoc, newDoc := frontmatter.Read(old), frontmatter.Read(now)
	if (oldDoc.Head == "") != (newDoc.Head == "") {
		errorf("the frontmatter appeared or disappeared")
		return problems
	}
	if maskTargets(oldDoc.Body) != maskTargets(newDoc.Body) {
		errorf("the body changed outside link destinations:\n%q\n%q", oldDoc.Body, newDoc.Body)
	}
	ol, nl := strings.SplitAfter(oldDoc.Head, "\n"), strings.SplitAfter(newDoc.Head, "\n")
	removed, added := lineDiff(ol, nl)
	for _, i := range removed {
		if k := owner(ol, i); pureComment(ol[i]) || !slices.Contains(keys, k) {
			errorf("frontmatter line %q (key %q) was removed or changed", ol[i], k)
		}
	}
	for _, j := range added {
		if k := owner(nl, j); pureComment(nl[j]) || !slices.Contains(keys, k) {
			errorf("frontmatter line %q (key %q) was added", nl[j], k)
		}
	}
	return problems
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A full run over the fixture changes only link destinations, patched key lines and removed reserved
// blocks; line endings, a BOM, a missing final newline, comments and quoting stay; a second run is empty.
func TestMigrateBytePreservation(t *testing.T) {
	fixture := bytesFixture()
	files := map[string]string{}
	for p, f := range fixture {
		files[p] = f.text
	}
	root := migrateCatalogue(t, "", files, "a@b.c")
	r := migrate(t, root, "--actor", "*=human:a", "--apply")
	if !r.Applied {
		t.Fatalf("not applied: %+v", r.Findings)
	}
	paths := make([]string, 0, len(fixture))
	for p := range fixture {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		f := fixture[p]
		got := read1(t, root, p)
		if f.reserved {
			if _, err := os.Stat(filepath.Join(root, p)); err != nil {
				t.Fatal(err)
			}
		}
		if (got != f.text) != f.changed {
			t.Errorf("%s: changed = %v, want %v:\n%q", p, got != f.text, f.changed, got)
		}
		assertConfined(t, p, f.text, got, f.keys, f.reserved)
	}
	// spot checks of what was planned, so a run that migrated nothing cannot pass
	if got := read1(t, root, "b/crlf.md"); !strings.Contains(got, "status: deprecated  # old\r\n") || !strings.Contains(got, "tags: [a, b]\r\n") ||
		!strings.Contains(got, "[x](target.md) and [y](../sib/s.md \"Title\").\r\nlast line\r\n") {
		t.Errorf("b/crlf.md:\n%q", got)
	}
	if got := read1(t, root, "b/nofinal.md"); got != "---\ntype: Note\nstatus: stable\n---\n[x](target.md)" {
		t.Errorf("b/nofinal.md: %q", got)
	}
	wantLinks := "---\ntype: Note\n---\n[u](ümlaut.md) [s](<my%20note.md>) [e](my%20note.md \"T\") [t](../sib/s.md 'single') [a](target.md#h)\n" +
		"`[c](/b/target.md)` <!-- [d](/b/target.md) -->\n```\n[f](/b/target.md)\n```\n[rel](target.md) [web](https://x.org/b/a.md) [[wiki]]\n\n[ref]: target.md \"Def\"\n"
	if got := read1(t, root, "b/links.md"); got != wantLinks {
		t.Errorf("b/links.md:\n%s\nwant\n%s", got, wantLinks)
	}
	again := migrate(t, root, "--actor", "*=human:a")
	if len(again.Files) != 0 {
		t.Errorf("a second run plans %d file(s): %+v", len(again.Files), again.Files)
	}
}

// statusDecided are the status values D37 maps to another value.
var statusDecided = []string{"obsolete", "deleted", "archived", "accepted", "active", "passive", "todo", "planned", "in-bearbeitung", "experimental"}

// stepKeys are the keys a full run really patches in the file with this text: `status` when its value
// has another decision, `tags` when it is a scalar with a comma, `timestamp` when present (and
// `generated` when it is then written), `okf_version` in a root index. Nothing else may change.
func stepKeys(name, text string) []string {
	doc := frontmatter.Read(text)
	if doc.Err != "" || doc.Head == "" {
		return nil
	}
	var keys []string
	if n := frontmatter.Deref(frontmatter.Lookup(doc.Root, "status")); n != nil && n.Kind == yaml.ScalarNode && slices.Contains(statusDecided, n.Value) {
		keys = append(keys, "status")
	}
	if n := frontmatter.Deref(frontmatter.Lookup(doc.Root, "tags")); n != nil && n.Kind == yaml.ScalarNode && frontmatter.IsString(n) &&
		strings.Contains(n.Value, ",") && n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0 {
		keys = append(keys, "tags")
	}
	if frontmatter.Has(doc.Root, "timestamp") {
		keys = append(keys, "timestamp")
		if !frontmatter.Has(doc.Root, "generated") {
			keys = append(keys, "generated")
		}
	}
	if filepath.Base(name) == "index.md" {
		keys = append(keys, "okf_version")
	}
	return keys
}

// stressBundle is the yamlpatch stress files as a bundle `st`: each parseable one gets a `timestamp`
// (unless it holds one), a scalar `tags` (unless it holds tags) and a link line behind its body.
func stressBundle(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob("../yamlpatch/testdata/stress/*.md")
	if err != nil || len(paths) == 0 {
		t.Fatalf("stress files: %d, %v", len(paths), err)
	}
	files := map[string]string{"st/index.md": "---\nokf_version: \"0.2\"\n---\n", "st/target.md": "---\ntype: Note\n---\nx\n"}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if doc := frontmatter.Read(text); doc.Err == "" && doc.Head != "" && doc.Root.Style == 0 {
			eol := eolOf(text)
			add := ""
			if !frontmatter.Has(doc.Root, "timestamp") && !frontmatter.Has(doc.Root, "generated") {
				add += "timestamp: 2026-01-01" + eol
			}
			if !frontmatter.Has(doc.Root, "tags") {
				add += "tags: p, q" + eol
			}
			if i := strings.Index(text, "\n"); i >= 0 {
				text = text[:i+1] + add + text[i+1:]
			}
		}
		if strings.HasSuffix(text, "\n") {
			text += "[l](/st/target.md)" + eolOf(text)
		} else {
			text += eolOf(text) + "[l](/st/target.md)"
		}
		files["st/"+filepath.Base(p)] = text
	}
	return files
}

// refusedFile is the stress file a run's error names, "" when it names none.
func refusedFile(err error) string {
	if err == nil {
		return ""
	}
	m := regexp.MustCompile(`st/[^:\s]+\.md`).FindString(err.Error())
	return m
}

// Over the stress files a migrate run leaves a file unchanged, changes it within the lines of the keys a
// step patches and the link destinations, or refuses it: the run names the file and writes nothing. The
// run over the files it accepts is then repeatable.
func TestMigrateBytePreservationStressFiles(t *testing.T) {
	files := stressBundle(t)
	originals := map[string]string{}
	for p, tx := range files {
		originals[p] = tx
	}
	refused := map[string]bool{}
	var root string
	for {
		root = migrateCatalogue(t, "", files, "a@b.c")
		_, err := runErr(t, root, "migrate", "--actor", "*=human:a", "--apply")
		if bad := refusedFile(err); bad != "" && !refused[bad] {
			refused[bad] = true
			delete(files, bad)
			continue
		} else if err != nil {
			t.Fatalf("migrate: %v", err)
		}
		break
	}
	if len(files) < 50 {
		t.Errorf("refused %d of %d files", len(refused), len(originals))
	}
	// a refused file is named; an unparseable one is reported as blocking the version
	again := migrate(t, root, "--actor", "*=human:a")
	blocked := map[string]bool{}
	for _, f := range again.Findings {
		if f.Step == "version" {
			for p := range files {
				if strings.Contains(f.Detail, p+": unreadable frontmatter") {
					blocked[p] = true
				}
			}
		}
	}
	changed := 0
	for p := range files {
		if p == "st/index.md" {
			continue
		}
		got := read1(t, root, p)
		if got != originals[p] {
			changed++
		}
		if frontmatter.Read(originals[p]).Err != "" && got != originals[p] && !strings.Contains(got, "[l](target.md)") {
			t.Errorf("%s: an unparseable file changed", p)
		}
		assertConfined(t, p, originals[p], got, stepKeys(p, originals[p]), false)
		if frontmatter.Read(originals[p]).Err != "" && !blocked[p] {
			t.Errorf("%s: unparseable, but no finding names it", p)
		}
	}
	if changed < 30 {
		t.Errorf("only %d stress files changed", changed)
	}
	if len(again.Files) != 0 {
		t.Errorf("a second run plans %d file(s): %+v", len(again.Files), again.Files[0])
	}
}

// The confinement check is not vacuous: a deleted comment inside the tags block, an edited key that no
// step touches and a changed line ending are each reported.
func TestConfinementCatchesMutations(t *testing.T) {
	raw, err := os.ReadFile("../yamlpatch/testdata/stress/06-tags-comments.md")
	if err != nil {
		t.Fatal(err)
	}
	old := string(raw)
	if keys := stepKeys("st/06-tags-comments.md", old); len(keys) != 0 {
		t.Fatalf("06-tags-comments.md needs no step, keys %v", keys)
	}
	comment := regexp.MustCompile(`(?m)^[ \t]+#[^\n]*\n`).FindString(old)
	if comment == "" {
		t.Fatal("no in-between comment in 06-tags-comments.md")
	}
	if len(confinement("06", old, strings.Replace(old, comment, "", 1), []string{"tags"}, false)) == 0 {
		t.Error("a deleted comment line inside the tags block went unnoticed")
	}
	if len(confinement("06", old, strings.Replace(old, "type:", "kind:", 1), stepKeys("st/06.md", old), false)) == 0 {
		t.Error("an edited key no step touches went unnoticed")
	}
	if len(confinement("crlf", "---\r\ntype: A\r\n---\r\nx\r\n", "---\r\ntype: A\r\n---\nx\r\n[l](a.md)", nil, false)) == 0 {
		t.Error("a changed line ending went unnoticed")
	}
}
