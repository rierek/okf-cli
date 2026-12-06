package okflink

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkForms(t *testing.T) {
	l, root := mini(t)
	at := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	for _, tc := range []struct {
		src, dst string
		rooted   bool
		want     string
	}{
		{"alpha/links.md", "alpha/target.md", false, "target.md"},
		{"alpha/links.md", "alpha/target.md", true, "/target.md"},
		{"alpha/concepts/legacy.md", "alpha/target.md", false, "../target.md"},
		{"alpha/concepts/legacy.md", "alpha/assets/data.csv", true, "/assets/data.csv"},
		{"alpha/links.md", "alpha/concepts/legacy.md", false, "concepts/legacy.md"},
		{"alpha/links.md", "alpha/links.md", false, "links.md"},
		{"alpha/links.md", "alpha/links.md", true, "/links.md"},
		{"alpha/links.md", "beta/page.md", false, "../beta/page.md"},
		{"alpha/links.md", "beta/page.md", true, "../beta/page.md"},
		{"alpha/concepts/legacy.md", "beta/page.md", true, "../../beta/page.md"},
		{"alpha/links.md", "TYPES.md", true, "../TYPES.md"},
		{"alpha/links.md", "alpha/my note.md", false, "my%20note.md"},
		{"alpha/links.md", "alpha/grüße.md", false, "grüße.md"},
		{"alpha/links.md", "_archive/gamma/old.md", true, "../_archive/gamma/old.md"},
	} {
		if got := l.Link(at(tc.src), at(tc.dst), tc.rooted); got != tc.want {
			t.Errorf("Link(%s, %s, %v) = %q, want %q", tc.src, tc.dst, tc.rooted, got, tc.want)
		}
	}
}

func TestEncodePath(t *testing.T) {
	for in, want := range map[string]string{
		"a b/c.md":            "a%20b/c.md",
		"x#y%z(1)&:?*.md":     "x%23y%25z%281%29%26%3A%3F%2A.md",
		"keep-._~09azAZ.md":   "keep-._~09azAZ.md",
		"\u00fc.md":           "\u00fc.md",
		"u\u0308.md":          "\u00fc.md", // NFD in, NFC out
		"[a]|b\\c\"<>^`{}.md": "%5Ba%5D%7Cb%5Cc%22%3C%3E%5E%60%7B%7D.md",
	} {
		if got := EncodePath(in); got != want {
			t.Errorf("EncodePath(%q) = %q, want %q", in, got, want)
		}
	}
}

// Link(src, dst) resolves from src back to dst for every awkward name.
func TestLinkRoundTrip(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".okf.toml"), "")
	write(t, filepath.Join(root, "TYPES.md"), "x")
	for _, b := range []string{"a", "b"} {
		write(t, filepath.Join(root, b, "index.md"), "---\nokf_version: \"0.3\"\n---\n")
	}
	names := []string{
		"plain.md", "sp ace.md", "\u00e4.md", "o\u0308.md", "a\u00a0b.md", "h#sh.md", "100%.md", "p(a)r.md", "c:o.md",
		"a&b.md", "q?x.md", "s;e,m=.md", "sub/deep/nested.md", "sub dir/\u00e4 x.md", "http:x.md",
	}
	var files []string
	for _, b := range []string{"a", "b"} {
		for _, n := range names {
			p := filepath.Join(root, b, filepath.FromSlash(n))
			write(t, p, "x")
			files = append(files, p)
		}
	}
	sources := files // a catalogue-root file is a target only: it lies in no bundle
	files = append(files[:len(files):len(files)], filepath.Join(root, "TYPES.md"))
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range sources {
		for _, dst := range files {
			for _, rooted := range []bool{false, true} {
				link := l.Link(src, dst, rooted)
				got := l.Resolve(src, link, BodyLink)
				want, err1 := os.Stat(dst)
				have, err2 := os.Stat(got.Abs)
				if !got.Exists || err1 != nil || err2 != nil || !os.SameFile(want, have) {
					t.Fatalf("Link(%s, %s, %v) = %q resolves to %+v", src, dst, rooted, link, got)
				}
			}
		}
	}
}
