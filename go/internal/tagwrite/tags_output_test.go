package tagwrite_test

import (
	"strings"
	"testing"

	"github.com/rierek/okf-cli/go/internal/okferr"
)

const tagsOutputFM = "---\ntype: Note\ntags:\n  - alpha\n  - beta\n---\n"

func tagsOutputRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeAll(t, root, map[string]string{
		"b/one.md":   tagsOutputFM,
		"b/two.md":   "---\ntype: Note\ntags:\n  - alpha\n---\n",
		"TAGS.md":    "| Tag | Description |\n|---|---|\n| `alpha` | first |\n",
		".okf.toml":  "",
		"b/index.md": "",
	})
	return root
}

func TestTagsListIsATableWithSummary(t *testing.T) {
	out := run(t, tagsOutputRoot(t), "tags")
	if want := "Tag    Count\nalpha  2\nbeta   1\ntags: 2 tags\n"; out != want {
		t.Errorf("tags:\n%q\nwant\n%q", out, want)
	}
	if out := run(t, tagsOutputRoot(t), "tags", "--singletons"); out != "Tag   Count\nbeta  1\ntags: 1 singleton tag\n" {
		t.Errorf("tags --singletons: %q", out)
	}
}

func TestTagsSearchPrintsATablePerQuery(t *testing.T) {
	out := run(t, tagsOutputRoot(t), "tags", "alpha", "zzzzqq")
	want := "searched: alpha\nTag    Count\nalpha  2\n\nsearched: zzzzqq\nno match \u2014 new tag\ntags: 1 match for 2 queries\n"
	if out != want {
		t.Errorf("tags alpha zzzzqq:\n%q\nwant\n%q", out, want)
	}
}

func TestTagsValidateNamesTheNextRegistration(t *testing.T) {
	out, err := runErr(t, tagsOutputRoot(t), "tags", "--validate", "alpha", "newtag", "other")
	if err == nil {
		t.Fatal("unknown tags did not end non_conformant")
	}
	if code := okferr.As(err).Code(); code != 4 {
		t.Errorf("tags --validate exit code = %d, want 4", code)
	}
	want := "Tag     Status\nalpha   ok\nnewtag  missing\nother   missing\ntags: 3 tags checked, 2 unknown\n" +
		"Next: okf tags --register newtag \"<description>\"\n"
	if out != want {
		t.Errorf("tags --validate:\n%q\nwant\n%q", out, want)
	}
	out, err = runErr(t, tagsOutputRoot(t), "tags", "--validate", "alpha")
	if err != nil || out != "Tag    Status\nalpha  ok\ntags: 1 tag checked, 0 unknown\n" {
		t.Errorf("tags --validate alpha: %q, %v", out, err)
	}
}

func TestTagVerbsPreviewNamesApplyThenCheck(t *testing.T) {
	root := tagsOutputRoot(t)
	out := run(t, root, "merge-tags", "beta", "--into", "alpha")
	if !strings.HasSuffix(out, "merge-tags: 1 file would be rewritten, 0 unparseable \u2014 beta -> alpha\nNext: okf merge-tags beta --into alpha --apply\n") {
		t.Errorf("preview:\n%s", out)
	}
	out = run(t, root, "merge-tags", "beta", "--into", "alpha", "--apply")
	if !strings.HasSuffix(out, "merge-tags: 1 file rewritten, 0 unparseable \u2014 beta -> alpha\nNext: okf check\n") {
		t.Errorf("apply:\n%s", out)
	}
	out = run(t, root, "remove-tags", "alpha")
	if !strings.HasSuffix(out, "remove-tags: 2 files would be rewritten, 2 emptied, 0 unparseable \u2014 removed alpha\nNext: okf remove-tags alpha --apply\n") {
		t.Errorf("remove-tags preview:\n%s", out)
	}
	if out := run(t, root, "remove-tags", "gone"); out != "remove-tags: 0 files would be rewritten, 0 emptied, 0 unparseable \u2014 removed gone\n" {
		t.Errorf("remove-tags without a change must print no Next: %q", out)
	}
}

func TestNormalizeTagsPreviewNamesApply(t *testing.T) {
	root := t.TempDir()
	writeAll(t, root, map[string]string{"b/one.md": "---\ntype: Note\ntags: [a, b]\n---\n"})
	out := run(t, root, "normalize-tags")
	if !strings.HasSuffix(out, "normalize-tags: 1 file would be rewritten, 0 unparseable\nNext: okf normalize-tags --apply\n") {
		t.Errorf("normalize-tags:\n%s", out)
	}
}

func TestTagVerbsNameAnUnparseableFile(t *testing.T) {
	root := tagsOutputRoot(t)
	writeAll(t, root, map[string]string{"b/broken.md": "---\n: [\n---\n"})
	out := run(t, root, "merge-tags", "beta", "--into", "alpha")
	for _, want := range []string{"unparseable", "b/broken.md", "1 unparseable"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}
