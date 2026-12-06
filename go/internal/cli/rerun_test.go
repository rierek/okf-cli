package cli

import (
	"slices"
	"testing"
)

func TestRerun(t *testing.T) {
	for _, c := range []struct {
		argv []string
		add  string
		drop []string
		want string
	}{
		{[]string{"--root", "/tmp/a b", "migrate", "x", "--json"}, "--apply", nil, "okf --root '/tmp/a b' migrate x --apply"},
		{[]string{"reindex", "b", "--check"}, "", []string{"--check"}, "okf reindex b"},
		{[]string{"reindex", "b", "--chec", "--js"}, "", []string{"--check"}, "okf reindex b"},
		{[]string{"glossary", "add", "--dry", "--name", "--d x"}, "", []string{"--dry-run"}, "okf glossary add --name '--d x'"},
		{[]string{"migrate", "--apply"}, "--apply", nil, "okf migrate --apply"},
		{[]string{"find", "it's"}, "", nil, `okf find 'it'\''s'`},
	} {
		a := &Args{Argv: c.argv}
		if got := a.Rerun(c.add, c.drop...); got != c.want {
			t.Errorf("Rerun(%q, %q) on %q = %q, want %q", c.add, c.drop, c.argv, got, c.want)
		}
	}
}

func TestParseKeepsArgv(t *testing.T) {
	argv := []string{"list", "--json"}
	parsed, err := NewApp().Parse(argv)
	if err != nil || !slices.Equal(parsed.Args.Argv, argv) {
		t.Errorf("Argv = %v, %v", parsed, err)
	}
}
