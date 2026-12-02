package semantic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/where"
)

func noFilter(t *testing.T) *where.FindFilters {
	t.Helper()
	f, err := where.CompileWhere(nil, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func configure(t *testing.T, section string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "okf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "okf", "config.toml"), []byte(section), 0o644); err != nil {
		t.Fatal(err)
	}
}

func catalogueWith(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(root, "b", name+".md"), []byte("---\ntype: Note\ntitle: "+name+"\n---\n\nbody "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A fill with the configured model stores vectors of that model with the length the endpoint
// returned, and the arm reads only vectors of the configured model.
func TestFillStoresTheConfiguredModelAndTheArmReadsOnlyThatModel(t *testing.T) {
	root := catalogueWith(t)
	db := filepath.Join(root, ".tagvec", "tag_vectors.sqlite")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	embed := func(texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i := range out {
			out[i] = []float32{1, float32(i), 3}
		}
		return out, nil
	}
	written, _, err := fill(root, db, "model-a", embed, os.Stderr)
	if err != nil || written != 2 {
		t.Fatalf("fill model-a = %d, %v; want 2 rows", written, err)
	}
	if _, _, err := fill(root, db, "model-b", embed, os.Stderr); err != nil {
		t.Fatal(err)
	}
	for model, want := range map[string]int{"model-a": 2, "model-b": 2, "model-c": 0} {
		vecs, found, _, err := loadConceptVectors(db, model, noFilter(t))
		if err != nil || len(vecs) != want || found != (want > 0) {
			t.Errorf("%s: %d vectors, found %v, err %v; want %d", model, len(vecs), found, err, want)
		}
		for _, v := range vecs {
			if len(v.Vec) != 3 {
				t.Errorf("%s: dimension %d, want the 3 the endpoint returned", model, len(v.Vec))
			}
		}
	}
	// the same texts under the same model are current: nothing left to embed
	if again, _, err := fill(root, db, "model-a", embed, os.Stderr); err != nil || again != 0 {
		t.Errorf("second fill = %d, %v; want 0", again, err)
	}
}

func TestRankingNamesAnUnsetKeyAndKeepsTheArmOptional(t *testing.T) {
	configure(t, "[embedding]\nendpoint = \"http://127.0.0.1:1/v1/embeddings\"\nmodel = \"m\"\nkey_env = \"OKF_TEST_UNSET_KEY\"\n")
	t.Setenv("OKF_TEST_UNSET_KEY", "")
	root := catalogueWith(t)
	db := filepath.Join(root, ".tagvec", "tag_vectors.sqlite")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fill(root, db, "m", func(texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i := range out {
			out[i] = []float32{1}
		}
		return out, nil
	}, os.Stderr); err != nil {
		t.Fatal(err)
	}
	var notes []string
	got, err := Ranking(root, "query", 5, noFilter(t), func(s string) { notes = append(notes, s) })
	if err != nil || len(got) != 0 || len(notes) != 1 || !strings.Contains(notes[0], "OKF_TEST_UNSET_KEY not set") {
		t.Errorf("ranking %v, err %v, notes %q; want no hits and one note naming OKF_TEST_UNSET_KEY", got, err, notes)
	}
}

func TestRankingFailsOnInvalidEmbeddingSettings(t *testing.T) {
	configure(t, "[embedding]\nendpoint = \"http://h/v1\"\nmodel = \"m\"\napi_key = \"x\"\n")
	root := catalogueWith(t)
	if _, err := Ranking(root, "q", 5, noFilter(t), func(string) {}); err != nil {
		t.Errorf("a catalogue without a store must not read the settings: %v", err)
	}
	db := filepath.Join(root, ".tagvec", "tag_vectors.sqlite")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Ranking(root, "q", 5, noFilter(t), func(string) {}); err == nil || !strings.Contains(err.Error(), "api_key") {
		t.Errorf("err = %v; want the invalid key named", err)
	}
}
