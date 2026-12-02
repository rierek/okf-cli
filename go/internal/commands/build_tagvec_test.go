package commands_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildTagvecHasNoModelOption(t *testing.T) {
	if _, err := testApp().Parse([]string{"build-tagvec", "--model", "x"}); err == nil {
		t.Fatal("build-tagvec still takes --model")
	}
}

func TestBuildTagvecProduceEmbedsWithTheConfiguredModelOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"index":0,"embedding":[0.5,0.25]}]}`))
	}))
	defer srv.Close()
	embeddingConfig(t, "[embedding]\nendpoint = \""+srv.URL+"\"\nmodel = \"configured-model\"\n")
	root := t.TempDir()
	write(t, root, "b/c.md", note+"text\n")
	out := mustRun(t, root, "build-tagvec", "--produce", "--target", "concepts")
	if !strings.Contains(out, "configured-model: 1 concept(s)") || !strings.Contains(out, "configured-model: wrote 1/1 concept row(s)") {
		t.Errorf("output:\n%s", out)
	}
	if strings.Contains(out, "voyage") || strings.Contains(out, "bge") {
		t.Errorf("another model appears in the output:\n%s", out)
	}
}

func TestBuildTagvecProduceWithUnsetKeyEnvFailsAndWritesNothing(t *testing.T) {
	embeddingConfig(t, "[embedding]\nendpoint = \"http://127.0.0.1:1/v1\"\nmodel = \"m\"\nkey_env = \"OKF_TEST_TAGVEC_KEY\"\n")
	t.Setenv("OKF_TEST_TAGVEC_KEY", "")
	root := t.TempDir()
	write(t, root, "b/c.md", note+"text\n")
	_, err := run(t, root, "build-tagvec", "--produce", "--target", "concepts")
	if err == nil || !strings.Contains(err.Error(), "OKF_TEST_TAGVEC_KEY") {
		t.Fatalf("err = %v; want a failure naming OKF_TEST_TAGVEC_KEY", err)
	}
	if _, serr := os.Stat(filepath.Join(root, ".tagvec")); !os.IsNotExist(serr) {
		t.Errorf("nothing may be written: %v", serr)
	}
	// the dry run needs no key
	if _, err := run(t, root, "build-tagvec", "--target", "concepts"); err != nil {
		t.Errorf("dry run: %v", err)
	}
}
