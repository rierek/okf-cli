package tagwrite_test

import (
	"reflect"
	"strings"
	"testing"
)

// A file whose frontmatter does not parse is one finding `unreadable-frontmatter`, in the dry-run and
// in the apply alike, and its bytes stay.
func TestMigrateReportsUnreadableFrontmatter(t *testing.T) {
	bad := "---\ntype: Note\ndescription: has: a colon\ntimestamp: 2026-01-01\n---\n[l](/c/ok.md)\n"
	root := migrateCatalogue(t, "", map[string]string{
		"c/index.md": legacyRoot, "c/ok.md": fm + "x\n", "c/bad.md": bad, "c/sub/bad2.md": "---\nkey: [unclosed\n---\nx\n",
	}, "a@b.c")
	findings := func(r migrateReport) (out []string) {
		for _, f := range r.Findings {
			if f.Kind == "unreadable-frontmatter" {
				out = append(out, f.Path+" "+f.Step)
			}
		}
		return out
	}
	dry := migrate(t, root, "--actor", "*=human:a")
	applied := migrate(t, root, "--actor", "*=human:a", "--apply")
	want := []string{"c/bad.md frontmatter", "c/sub/bad2.md frontmatter"}
	if got := findings(dry); !reflect.DeepEqual(got, want) {
		t.Errorf("dry-run findings = %v, want %v", got, want)
	}
	if got := findings(applied); !reflect.DeepEqual(got, want) {
		t.Errorf("apply findings = %v, want %v", got, want)
	}
	if got := read1(t, root, "c/bad.md"); got != bad {
		t.Errorf("c/bad.md changed:\n%s", got)
	}
	if got := read1(t, root, "c/sub/bad2.md"); !strings.HasPrefix(got, "---\nkey: [unclosed") {
		t.Errorf("c/sub/bad2.md changed:\n%s", got)
	}
}

// A block without its closing `---` is unreadable too (its head is not a body whose links migrate), and a
// file that is not valid UTF-8 is a finding `not-utf-8`; both stay byte for byte, dry-run and apply alike,
// and both keep the bundle at its version.
func TestMigrateReportsUnclosedFrontmatterAndNotUTF8(t *testing.T) {
	unclosed := "---\ntype: Note\ntimestamp: 2026-01-01\n[l](/c/ok.md)\n"
	binary := "---\ntype: Note\n---\n\xff\xfe [l](/c/ok.md)\n"
	root := migrateCatalogue(t, "", map[string]string{
		"c/index.md": legacyRoot, "c/ok.md": fm + "x\n", "c/unclosed.md": unclosed, "c/binary.md": binary,
	}, "a@b.c")
	kinds := func(r migrateReport) (out []string) {
		for _, f := range r.Findings {
			if f.Step == "frontmatter" {
				out = append(out, f.Path+" "+f.Kind+" "+f.Detail)
			}
		}
		return out
	}
	dry := migrate(t, root, "--actor", "*=human:a")
	applied := migrate(t, root, "--actor", "*=human:a", "--apply")
	want := []string{"c/binary.md not-utf-8 the file is not valid UTF-8; it is left unchanged",
		"c/unclosed.md unreadable-frontmatter the closing `---` line is missing; the file is left unchanged"}
	if got := kinds(dry); !reflect.DeepEqual(got, want) {
		t.Errorf("dry-run findings = %v, want %v", got, want)
	}
	if got := kinds(applied); !reflect.DeepEqual(got, want) {
		t.Errorf("apply findings = %v, want %v", got, want)
	}
	for p, text := range map[string]string{"c/unclosed.md": unclosed, "c/binary.md": binary} {
		if got := read1(t, root, p); got != text {
			t.Errorf("%s changed:\n%q", p, got)
		}
	}
	if got := read1(t, root, "c/index.md"); !strings.Contains(got, `okf_version: "0.2"`) {
		t.Errorf("the version was bumped:\n%s", got)
	}
}
