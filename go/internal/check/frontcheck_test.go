package check_test

import (
	"strings"
	"testing"
)

// §4: a repeated key is okf/frontmatter/duplicate-key and no parseable finding; a block that does not
// parse is okf/frontmatter/parseable.
func TestFrontmatterBlockFindings(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":     "",
		"b/index.md":    index3,
		"b/dup.md":      "---\ntype: Note\ntitle: A\ntitle: B\n---\n",
		"b/bad.md":      "---\ntype: Note\ntitle: [x\n---\n",
		"b/unclosed.md": "---\ntype: Note\n",
	})
	out, code := run(t, root)
	got := findings(out)
	for _, want := range []string{"ERROR okf/frontmatter/duplicate-key b/dup.md", "ERROR okf/frontmatter/parseable b/bad.md", "ERROR okf/frontmatter/parseable b/unclosed.md"} {
		if !has(got, want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	if has(got, "ERROR okf/frontmatter/parseable b/dup.md") || !strings.Contains(out, "repeats the key 'title'") || code == 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// §3.2: a file without frontmatter or type is a warning, never an error; the local profile exempts
// readme.md and index-map.md, a bundle read without the profile does not.
func TestNotConceptIsAWarning(t *testing.T) {
	files := map[string]string{
		"b/index.md":     index3,
		"b/plain.md":     "# Plain\n",
		"b/untyped.md":   "---\ntitle: T\n---\n",
		"b/readme.md":    "# Readme\n",
		"b/index-map.md": "# Map\n",
	}
	local := files
	local[".okf.toml"] = ""
	out, code := run(t, tree(t, local))
	got := findings(out)
	for _, want := range []string{"WARNING okf/concept/not-concept b/plain.md", "WARNING okf/concept/not-concept b/untyped.md"} {
		if !has(got, want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	for _, g := range got {
		if strings.Contains(g, "readme.md") || strings.Contains(g, "index-map.md") || strings.HasPrefix(g, "ERROR") {
			t.Errorf("unexpected finding %q", g)
		}
	}
	if code != 0 {
		t.Errorf("a warning gives exit %d", code)
	}
	delete(files, ".okf.toml")
	out, _ = run(t, tree(t, files))
	got = findings(out)
	if !has(got, "WARNING okf/concept/not-concept b/readme.md") || !has(got, "WARNING okf/concept/not-concept b/index-map.md") {
		t.Errorf("a bundle without the local profile must flag readme.md and index-map.md: %v", got)
	}
}

// §4, §4.1: string values, tags and extension keys.
func TestStringTagsAndExtensionFindings(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":  "",
		"b/index.md": "---\nokf_version: 0.3\n---\n",
		"b/a.md":     "---\ntype: Note\ntitle: 2026\ntags: a, b\ncolor: red\nx-own: 1\n---\n",
		"b/b.md":     "---\ntype: Note\ntags: solo\n---\n",
	})
	out, code := run(t, root, "--strict")
	got := findings(out)
	for _, want := range []string{
		"WARNING okf/frontmatter/string-value b/a.md", "WARNING okf/frontmatter/string-value b/index.md",
		"WARNING okf/frontmatter/tags-list b/a.md", "WARNING okf/frontmatter/tags-list b/b.md",
		"INFO okf/frontmatter/extension-prefix b/a.md",
	} {
		if !has(got, want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	if !strings.Contains(out, "single tag 'a, b'") || !strings.Contains(out, "color") || strings.Contains(out, "x-own") {
		t.Errorf("messages:\n%s", out)
	}
	if code == 0 {
		t.Errorf("--strict with warnings must fail, exit %d", code)
	}
	only := tree(t, map[string]string{".okf.toml": "", "b/index.md": index3 + "# B\n\nIntro.\n", "b/a.md": "---\ntype: Note\ncolor: red\n---\n"})
	if out, code := run(t, only, "--strict"); code != 0 {
		t.Errorf("an info finding must keep the --strict exit code, got %d\n%s", code, out)
	}
}
