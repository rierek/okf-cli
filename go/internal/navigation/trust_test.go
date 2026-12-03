package navigation_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// §5.3: an event before generated.at is not current, so the concept stays unverified.
func TestListTierCountsOnlyCurrentEvents(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"b/index.md": "---\ndescription: d\n---\n",
		"b/stale.md": "---\ntype: Note\ngenerated: {by: human:a, at: '2026-06-20T00:00:00Z'}\nverified: {by: human:a, at: '2026-06-01T00:00:00Z'}\n---\n",
		"b/team.md":  "---\ntype: Note\ngenerated: {by: human:a, at: '2026-06-20T00:00:00Z'}\nverified: {by: 'team:fpa', at: '2026-07-01T00:00:00Z'}\n---\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for where, path := range map[string]string{"tier = unverified": "b/stale", "tier = machine-confirmed": "b/team"} {
		if got := list(t, root, where); !strings.Contains(got, "path: "+path+"\n") {
			t.Errorf("--where %q does not list %s:\n%s", where, path, got)
		}
	}
}

// §7: any <scheme>:<id> is an actor, so verify takes team:fpa.
func TestVerifyAcceptsAnyActorScheme(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b", "a.md"), []byte("---\ntype: Note\n---\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	parsed, err := testApp().Parse([]string{"verify", "b/a", "--by", "team:fpa"})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	if _, err := parsed.Handler(root, parsed.Args); err != nil {
		t.Fatalf("verify --by team:fpa: %v", err)
	}
	written, _ := os.ReadFile(filepath.Join(root, "b", "a.md"))
	if !strings.Contains(string(written), "by: team:fpa") {
		t.Errorf("no event written:\n%s", written)
	}
}
