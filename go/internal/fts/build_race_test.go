package fts

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/rierek/okf-cli/go/internal/sqlstore"
)

// Several finds on an index of an older schema rebuild it together: each Build writes its own
// temp file, so none of them fails and the index that stays is a whole one.
func TestBuildRunsConcurrently(t *testing.T) {
	files := map[string]string{"b/index.md": "---\nokf_version: \"0.3\"\n---\n"}
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		files["b/"+name+".md"] = "---\ntype: Note\ntitle: " + name + "\n---\nbody of " + name + "\n"
	}
	root := indexed(t, files)
	for round := 0; round < 20; round++ {
		var wg sync.WaitGroup
		errs := make(chan error, 6)
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, _, err := Build(root, false); err != nil {
					errs <- err
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("round %d: concurrent Build failed: %v", round, err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(sqlstore.FTSPath(root)), "*.tmp")); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

// A file of the temp name a crashed build left behind does not fail the next build.
func TestBuildReplacesStaleTempFile(t *testing.T) {
	root := indexed(t, map[string]string{"b/index.md": "---\nokf_version: \"0.3\"\n---\n", "b/a.md": "---\ntype: Note\n---\nx\n"})
	if _, _, err := Build(root, false); err != nil { // makes a valid database to leave behind
		t.Fatal(err)
	}
	stale := sqlstore.FTSPath(root) + "." + strconv.Itoa(os.Getpid()) + "." + strconv.Itoa(int(buildSeq.Load()+1)) + ".tmp"
	data, err := os.ReadFile(sqlstore.FTSPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Build(root, false); err != nil {
		t.Fatalf("stale temp file broke the build: %v", err)
	}
}
