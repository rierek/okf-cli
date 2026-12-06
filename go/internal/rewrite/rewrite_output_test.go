package rewrite

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/stdio"
)

var testApp = sync.OnceValue(func() *cli.App {
	app := cli.NewApp()
	Register(app)
	return app
})

func runText(t *testing.T, root string, args ...string) string {
	t.Helper()
	parsed, err := testApp().Parse(args)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	if _, err := parsed.Handler(root, parsed.Args); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestRewritePathOutputSummaryAndNext(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("see docs/old.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runText(t, root, "rewrite-path", "docs/old.md", "docs/new.md", "--check")
	if want := "rewrite-path: would write 1 file\nNext: okf rewrite-path docs/old.md docs/new.md\n"; !strings.HasSuffix(out, want) {
		t.Errorf("check run lacks %q:\n%s", want, out)
	}
	out = runText(t, root, "rewrite-path", "docs/old.md", "docs/new.md")
	if want := "rewrite-path: written 1 file\nNext: okf check\n"; !strings.HasSuffix(out, want) {
		t.Errorf("write run lacks %q:\n%s", want, out)
	}
	out = runText(t, root, "rewrite-path", "docs/old.md", "docs/new.md")
	if want := "rewrite-path: written 0 files\n"; !strings.HasSuffix(out, want) {
		t.Errorf("empty run lacks %q (and no Next):\n%s", want, out)
	}
}
