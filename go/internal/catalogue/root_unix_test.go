//go:build unix

package catalogue_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/rierek/okf-cli/go/internal/catalogue"
)

// An index.md that is a FIFO is no bundle declaration and must not block the walk.
func TestCatalogueRootIgnoresNonRegularIndex(t *testing.T) {
	dir := tree(t, map[string]string{"b/sub/a.md": ""})
	if err := syscall.Mkfifo(filepath.Join(dir, "b", "index.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgRoot, cfg := tree(t, nil), tree(t, map[string]string{})
	if err := os.MkdirAll(filepath.Join(cfg, "okf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "okf", "config.toml"), []byte("root = \""+cfgRoot+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Chdir(filepath.Join(dir, "b", "sub"))
	done := make(chan string, 1)
	go func() {
		got, _ := catalogue.CatalogueRoot("", false)
		done <- got
	}()
	select {
	case got := <-done:
		if got != cfgRoot {
			t.Errorf("CatalogueRoot = %q, want the configured root %q", got, cfgRoot)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("CatalogueRoot blocked on a FIFO index.md")
	}
}
