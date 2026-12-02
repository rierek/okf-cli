package yamlpatch_test

import (
	"errors"
	"strings"
	"testing"

	. "nas/volume1/data/git/okf-tools/go/internal/yamlpatch"
)

func TestSetPath(t *testing.T) {
	at := func(v string, path ...any) []Edit { return []Edit{SetPath(path, Str(v))} }
	runApply(t, []applyCase{
		{"top-level plain", f("superseded_by: /a.md  # why\nz: 1\n"), at("/b.md", "superseded_by"),
			f("superseded_by: /b.md  # why\nz: 1\n")},
		{"top-level single-quoted", f("superseded_by: '/a.md'\n"), at("/b.md", "superseded_by"), f("superseded_by: '/b.md'\n")},
		{"top-level double-quoted", f("superseded_by: \"/a.md\"\n"), at("/b.md", "superseded_by"), f("superseded_by: \"/b.md\"\n")},
		{"list item map key", f("sources:\n  - resource: a.csv\n    kind: x\n  - resource: 'b.csv'  # keep\n    kind: y\nz: 1\n"),
			at("c.csv", "sources", 1, "resource"),
			f("sources:\n  - resource: a.csv\n    kind: x\n  - resource: 'c.csv'  # keep\n    kind: y\nz: 1\n")},
		{"first key of an item", f("sources:\n  - resource: \"a.csv\"\n    kind: x\n"), at("b c.csv", "sources", 0, "resource"),
			f("sources:\n  - resource: \"b c.csv\"\n    kind: x\n")},
		{"map under map: executor", f("# lead\nexecutor:\n  resource: a.py\n  by: x\nz: 1\n"), at("b.py", "executor", "resource"),
			f("# lead\nexecutor:\n  resource: b.py\n  by: x\nz: 1\n")},
		{"map under map: attester, last key", f("attester:\n  by: x\n  resource: \"a.py\" # c\n"), at("b.py", "attester", "resource"),
			f("attester:\n  by: x\n  resource: \"b.py\" # c\n")},
		{"value that needs quotes", f("executor:\n  resource: a.py\n"), at("a: b", "executor", "resource"),
			f("executor:\n  resource: 'a: b'\n")},
		{"CRLF", crlf(f("executor:\n  resource: a.py\n  by: x\n")), at("b.py", "executor", "resource"),
			crlf(f("executor:\n  resource: b.py\n  by: x\n"))},
	})
}

func TestSetPathRejections(t *testing.T) {
	for _, c := range []struct {
		name, in string
		path     []any
		reason   string
	}{
		{"missing top key", f("a: 1\n"), []any{"b", "resource"}, "not in the frontmatter"},
		{"missing nested key", f("executor:\n  by: x\n"), []any{"executor", "resource"}, `no key "resource"`},
		{"key step on a list", f("sources:\n  - a\n"), []any{"sources", "resource"}, `no key "resource"`},
		{"index past the end", f("sources:\n  - resource: a\n"), []any{"sources", 1, "resource"}, "no list item 1"},
		{"index step on a map", f("executor:\n  resource: a\n"), []any{"executor", 0}, "no list item 0"},
		{"a mapping", f("executor:\n  resource: a\n"), []any{"executor"}, "takes a scalar"},
		{"a list", f("sources:\n  - a\n"), []any{"sources"}, "takes a scalar"},
		{"a block scalar", f("executor:\n  resource: |\n    a\n    b\n"), []any{"executor", "resource"}, "several lines"},
		{"a multi-line plain scalar", f("executor:\n  resource: a\n    b\n  by: x\n"), []any{"executor", "resource"}, "several lines"},
		{"a multi-line quoted scalar", f("executor:\n  resource: \"a\n    b\"\n"), []any{"executor", "resource"}, "several lines"},
		{"flow mapping", f("executor: {resource: a}\n"), []any{"executor", "resource"}, "flow style"},
		{"flow list", f("sources: [a, b]\n"), []any{"sources", 0}, "flow style"},
		{"flow item in block list", f("sources:\n  - {resource: a}\n"), []any{"sources", 0, "resource"}, "flow style"},
		{"empty path", f("a: 1\n"), nil, "starts with a key"},
		{"bad step type", f("a:\n  b: 1\n"), []any{"a", 1.5}, "key or a list index"},
		{"no frontmatter", "text\n", []any{"a"}, "not in the frontmatter"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Apply(c.in, SetPath(c.path, Str("x")))
			var rej *Rejection
			if !errors.As(err, &rej) || got != "" {
				t.Fatalf("Apply = %q, %v; want a *Rejection and no text", got, err)
			}
			if !strings.Contains(rej.Reason, c.reason) {
				t.Errorf("reason %q, want %q", rej.Reason, c.reason)
			}
		})
	}
	if _, err := Apply(f("a: 1\n"), SetPath([]any{"a"}, Map("k", Str("v")))); err == nil {
		t.Error("a mapping value was accepted")
	}
}
