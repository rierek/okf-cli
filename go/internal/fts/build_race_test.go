package fts

import (
	"sync"
	"testing"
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
}
