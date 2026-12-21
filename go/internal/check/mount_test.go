package check_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hullAndCatalogue writes a hull source (a bundle outside any catalogue) and the catalogue `kc` it is
// mounted in as `hull`; it returns the source root and the mount path.
func hullAndCatalogue(t *testing.T, config string) (source, mount string) {
	t.Helper()
	kc := tree(t, map[string]string{
		".okf.toml":    config,
		"TYPES.md":     "# Types\n\n| Type | Description |\n|---|---|\n| `Note` | A note. |\n",
		"sib/index.md": index3 + "# Sib\n\nIntro.\n",
		"sib/x.md":     concept(""),
	})
	source = tree(t, map[string]string{
		"index.md": index3 + "# Hull\n\nIntro.\n",
		"a.md":     "---\ntype: Mystery\n" + gen + "---\n[ok](../sib/x.md) [gone](../sib/gone.md) [self](b.md) [own](/b.md)\n",
		"b.md":     concept(""),
		"sub/c.md": concept("title: Sub\n"),
	})
	return source, filepath.Join(kc, "hull")
}

// `check --mount`: the hull source gets the catalogue profile, its TYPES.md and its sibling links,
// with paths relative to the source; without the flag only the okf/ rules run, with the same findings.
func TestCheckMount(t *testing.T) {
	source, mount := hullAndCatalogue(t, "")
	mounted, _ := run(t, source, "--mount", mount)
	got := findings(mounted)
	for want, n := range map[string]int{
		"WARNING kc/type/registered a.md": 1,
		"WARNING kc/link/resolves a.md":   1, // ../sib/gone.md; ../sib/x.md exists
	} {
		if c := countOf(got, want); c != n {
			t.Errorf("%q occurs %d times, want %d in\n%s", want, c, n, mounted)
		}
	}
	for _, g := range got {
		if strings.Contains(g, " okf/link/") {
			t.Errorf("unexpected finding %q", g)
		}
	}

	plain, _ := run(t, source)
	var okfMounted, okfPlain []string
	for _, g := range got {
		if strings.Contains(g, " okf/") {
			okfMounted = append(okfMounted, g)
		}
	}
	for _, g := range findings(plain) {
		if strings.Contains(g, " kc/") {
			t.Errorf("a kc/ finding without --mount: %q", g)
		}
		if strings.Contains(g, " okf/") {
			okfPlain = append(okfPlain, g)
		}
	}
	if strings.Join(okfMounted, "\n") != strings.Join(okfPlain, "\n") {
		t.Errorf("okf/ findings differ\nmounted: %v\nplain:   %v", okfMounted, okfPlain)
	}
}

func TestCheckMountRefusesWhatIsNoMount(t *testing.T) {
	source, mount := hullAndCatalogue(t, "")
	bare := tree(t, map[string]string{"x/a.md": "x"})
	catRoot := tree(t, map[string]string{".okf.toml": "", "b/index.md": index3})
	for name, c := range map[string]struct {
		root, mount, named string
	}{
		"no marker above the mount": {source, filepath.Join(bare, "x"), bare},
		"root is a catalogue":       {catRoot, mount, catRoot},
	} {
		out, code := run(t, c.root, "--mount", c.mount, "--json")
		if code != 2 || !strings.Contains(out, "invalid_input") {
			t.Errorf("%s: exit %d, want invalid_input (2)\n%s", name, code, out)
		}
		if !strings.Contains(out, c.named) {
			t.Errorf("%s: output does not name %s\n%s", name, c.named, out)
		}
	}
}

// The KC's `.okf.toml` applies: ignore_rules suppresses and types_source registers the types.
func TestCheckMountReadsTheCatalogueConfig(t *testing.T) {
	source, mount := hullAndCatalogue(t, "ignore_rules = [\"kc/link/resolves\"]\ntypes_source = \"OTHER.md\"\n")
	other := filepath.Join(filepath.Dir(mount), "OTHER.md")
	writeFile(t, other, "# Types\n\n| Type | Description |\n|---|---|\n| `Note` | A note. |\n| `Mystery` | Unknown. |\n")
	out, _ := run(t, source, "--mount", mount)
	for _, g := range findings(out) {
		if strings.Contains(g, " kc/") {
			t.Errorf("unexpected finding %q\n%s", g, out)
		}
	}
}

// A legacy `/<name>/…` link with the mount's own name resolves into the source tree, not into the KC
// copy of the bundle.
func TestCheckMountResolvesTheOwnNameIntoTheSource(t *testing.T) {
	source, mount := hullAndCatalogue(t, "")
	writeFile(t, filepath.Join(source, "index.md"), "---\nokf_version: \"0.2\"\n---\n# Hull\n\nIntro.\n")
	writeFile(t, filepath.Join(source, "a.md"), concept("")+"[in source](/hull/b.md) [only in copy](/hull/stale.md)\n")
	writeFile(t, filepath.Join(mount, "stale.md"), concept(""))
	out, _ := run(t, source, "--mount", mount)
	got := findings(out)
	for want, n := range map[string]int{
		"INFO kc/link/legacy-link a.md":  1, // /hull/b.md exists in the source
		"WARNING okf/link/resolves a.md": 1, // /hull/stale.md exists only in the KC copy
	} {
		if c := countOf(got, want); c != n {
			t.Errorf("%q occurs %d times, want %d in\n%s", want, c, n, out)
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

const registerOnly = "[register]\nscope = \"hull\"\nfile = \".glossary/hull.jsonl\"\n"

// A hull bundle that declares a glossary register in its own `.okf.toml` is still one bundle:
// `--mount` checks it like the bundle without the file. A root that is a catalogue stays refused,
// also with a root index.md with frontmatter.
func TestCheckMountAcceptsRegisterOnlyConfig(t *testing.T) {
	for name, c := range map[string]struct {
		config string
		files  map[string]string
		ok     bool
	}{
		"register only":           {registerOnly, nil, true},
		"empty config":            {"", nil, false},
		"copies only":             {"[register.copies]\nx = \"p/x.jsonl\"\n", nil, false},
		"register plus copies":    {registerOnly + "\n[register.copies]\nx = \"p/x.jsonl\"\n", nil, false},
		"register plus published": {registerOnly + "\n[published]\nown = \"/src/own\"\n", nil, false},
		"register plus TYPES.md":  {registerOnly, map[string]string{"TYPES.md": "x\n"}, false},
		"register plus SPEC.md":   {registerOnly, map[string]string{"SPEC.md": "x\n"}, false},
	} {
		source, mount := hullAndCatalogue(t, "")
		files := map[string]string{".okf.toml": c.config}
		for k, v := range c.files {
			files[k] = v
		}
		for rel, text := range files {
			if err := os.WriteFile(filepath.Join(source, rel), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		out, _ := run(t, source, "--mount", mount)
		if got := has(findings(out), "WARNING kc/type/registered a.md"); got != c.ok {
			t.Errorf("%s: checked = %v, want %v\n%s", name, got, c.ok, out)
		}
	}
}
