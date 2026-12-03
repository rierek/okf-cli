package check_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// git runs one git command in dir with a fixed identity.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@example.org", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeAt(t *testing.T, root, rel, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const driftConcept = "---\ntype: Note\ngenerated: { by: human:erik, at: 2020-01-01T00:00:00Z }\n---\n"

// D94: drift is measured where the content is authored. A body edit after generated.at drifts in an
// own bundle, not in a published copy or an external bundle.
func TestDriftSkipsPublishedAndExternalBundles(t *testing.T) {
	root := tree(t, map[string]string{
		".okf.toml":    "external = [\"ext\"]\n\n[published]\npub = \"/work/source\"\n",
		"own/index.md": index3 + "# O\n\nIntro.\n",
		"own/a.md":     driftConcept + "First.\n",
		"pub/index.md": index3 + "# P\n\nIntro.\n",
		"pub/a.md":     driftConcept + "First.\n",
		"ext/index.md": index3 + "# E\n\nIntro.\n",
		"ext/a.md":     driftConcept + "First.\n",
	})
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "init")
	for _, b := range []string{"own", "pub", "ext"} {
		writeAt(t, root, b+"/a.md", driftConcept+"Second.\n")
	}
	git(t, root, "commit", "-qam", "edit")
	got := findings(mustRun(t, root))
	if !has(got, "WARNING kc/trust/drift own/a.md") {
		t.Errorf("no drift in the own bundle: %v", got)
	}
	for _, g := range got {
		if g == "WARNING kc/trust/drift pub/a.md" || g == "WARNING kc/trust/drift ext/a.md" {
			t.Errorf("drift reported in a read-only bundle: %q", g)
		}
	}
}

func mustRun(t *testing.T, root string) string {
	t.Helper()
	out, _ := run(t, root)
	return out
}
