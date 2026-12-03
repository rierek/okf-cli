package navigation_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// list runs `okf list --where <expr>` against the root and returns what it printed.
func list(t *testing.T, root, where string) string {
	t.Helper()
	parsed, err := testApp().Parse([]string{"list", "--where", where})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	if _, err := parsed.Handler(root, parsed.Args); err != nil {
		t.Fatalf("list: %v", err)
	}
	return out.String()
}

// §3.2: a README.md is a concept only with a `type`; without one okf list does not show it.
func TestListShowsReadmeOnlyWithType(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"b/index.md":       "---\ndescription: d\n---\n",
		"b/README.md":      "---\ndescription: findme\n---\n# Readme\n",
		"b/sub/README.md":  "---\ntype: Runbook\ndescription: findme\n---\n# Runbook readme\n",
		"b/note.md":        "---\ntype: Note\ndescription: findme\n---\n",
		"b/number-type.md": "---\ntype: 2026\ndescription: findme\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := list(t, root, "description = findme")
	for path, want := range map[string]bool{
		"b/README": false, "b/number-type": false, "b/sub/README": true, "b/note": true,
	} {
		if has := bytes.Contains([]byte(got), []byte("path: "+path+"\n")); has != want {
			t.Errorf("%s listed = %v, want %v\n%s", path, has, want, got)
		}
	}
}

// §11.2: a scalar `tags` value is one tag, never split at commas; a list is item-wise.
func TestListReadsScalarTagsAsOneTag(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"b/index.md":  "---\ndescription: d\n---\n",
		"b/scalar.md": "---\ntype: Note\ntags: a, b\n---\n",
		"b/flow.md":   "---\ntype: Note\ntags: [a, b]\n---\n",
		"b/block.md":  "---\ntype: Note\ntags:\n  - a\n  - b\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for where, want := range map[string]map[string]bool{
		"tag = 'a, b'": {"b/scalar": true, "b/flow": false, "b/block": false},
		"tag = a":      {"b/scalar": false, "b/flow": true, "b/block": true},
	} {
		got := list(t, root, where)
		for path, listed := range want {
			if has := bytes.Contains([]byte(got), []byte("path: "+path+"\n")); has != listed {
				t.Errorf("--where %q: %s listed = %v, want %v\n%s", where, path, has, listed, got)
			}
		}
	}
}

// §5: a --where instant literal is an RFC 3339 date-time with an offset or a date (00:00 UTC).
func TestListInstantLiterals(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"b/index.md":    "---\ndescription: d\n---\n",
		"b/before.md":   "---\ntype: Note\nstale_after: 2026-11-30T23:59:59Z\n---\n",
		"b/on.md":       "---\ntype: Note\nstale_after: '2026-12-01'\n---\n",
		"b/after.md":    "---\ntype: Note\nstale_after: 2026-12-01T00:00:01Z\n---\n",
		"b/nooffset.md": "---\ntype: Note\nstale_after: 2026-11-01T00:00:00\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := list(t, root, "stale_after < 2026-12-01")
	for path, want := range map[string]bool{"b/before": true, "b/on": false, "b/after": false, "b/nooffset": false} {
		if has := bytes.Contains([]byte(got), []byte("path: "+path+"\n")); has != want {
			t.Errorf("%s listed = %v, want %v\n%s", path, has, want, got)
		}
	}

	parsed, err := testApp().Parse([]string{"list", "--where", "stale_after < 2026-12-01T00:00:00"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = parsed.Handler(root, parsed.Args)
	oe := okferr.As(err)
	if oe == nil || oe.Kind != okferr.InvalidInput || !strings.Contains(oe.Message, "date-time") || !strings.Contains(oe.Message, "date (") {
		t.Errorf("offset-less literal: err = %v, want an input error naming both forms", err)
	}
}

// §5.5: a malformed stale_after is never fresh; `staleness` replaces the field `stale`.
func TestListStaleness(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"b/index.md":  "---\ndescription: d\n---\n",
		"b/fresh.md":  "---\ntype: Note\nstale_after: 2999-01-01T00:00:00Z\n---\n",
		"b/absent.md": "---\ntype: Note\n---\n",
		"b/null.md":   "---\ntype: Note\nstale_after:\n---\n",
		"b/stale.md":  "---\ntype: Note\nstale_after: 2000-01-01\n---\n",
		"b/soon.md":   "---\ntype: Note\nstale_after: soon\n---\n",
		"b/nooff.md":  "---\ntype: Note\nstale_after: 2000-01-01T00:00:00\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for where, want := range map[string]map[string]bool{
		"staleness = fresh":     {"fresh": true, "absent": true, "null": true, "stale": false, "soon": false, "nooff": false},
		"staleness = stale":     {"fresh": false, "stale": true, "soon": false, "nooff": false},
		"staleness = malformed": {"fresh": false, "absent": false, "stale": false, "soon": true, "nooff": true},
	} {
		got := list(t, root, where)
		for name, listed := range want {
			if has := strings.Contains(got, "path: b/"+name+"\n"); has != listed {
				t.Errorf("--where %q: %s listed = %v, want %v\n%s", where, name, has, listed, got)
			}
		}
	}
	for where, wantInText := range map[string][]string{
		"staleness = soonish": {"fresh", "stale", "malformed"},
		"staleness < fresh":   {"fresh", "stale", "malformed"},
		"stale = true":        {"staleness"},
	} {
		parsed, err := testApp().Parse([]string{"list", "--where", where})
		if err != nil {
			t.Fatal(err)
		}
		_, err = parsed.Handler(root, parsed.Args)
		oe := okferr.As(err)
		if oe == nil || oe.Kind != okferr.InvalidInput {
			t.Errorf("--where %q: err = %v, want an input error", where, err)
			continue
		}
		for _, w := range wantInText {
			if !strings.Contains(oe.Message, w) {
				t.Errorf("--where %q: message %q lacks %q", where, oe.Message, w)
			}
		}
	}
}

// §5.5: the JSON records of list and read carry `staleness`, one of three strings, and no `stale`.
func TestJSONRecordsCarryStaleness(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"b/index.md": "---\ndescription: d\n---\n",
		"b/fresh.md": "---\ntype: Note\n---\n",
		"b/stale.md": "---\ntype: Note\nstale_after: 2000-01-01\n---\n",
		"b/soon.md":  "---\ntype: Note\nstale_after: soon\n---\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data := func(argv ...string) string {
		t.Helper()
		parsed, err := testApp().Parse(append(argv, "--json"))
		if err != nil {
			t.Fatal(err)
		}
		v, err := parsed.Handler(root, parsed.Args)
		if err != nil {
			t.Fatal(err)
		}
		b, err := pyjson.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	listed := data("list", "--where", "type = Note")
	for _, want := range []string{`"path": "b/fresh"`, `"staleness": "fresh"`, `"staleness": "stale"`, `"staleness": "malformed"`} {
		if !strings.Contains(listed, want) {
			t.Errorf("list lacks %s:\n%s", want, listed)
		}
	}
	for name, want := range map[string]string{"b/fresh": "fresh", "b/stale": "stale", "b/soon": "malformed"} {
		if got := data("read", name); !strings.Contains(got, `"staleness": "`+want+`"`) || strings.Contains(got, `"stale":`) {
			t.Errorf("read %s: %s, want staleness %s", name, got, want)
		}
	}
	if strings.Contains(listed, `"stale":`) {
		t.Errorf("list still carries `stale`:\n%s", listed)
	}
}
