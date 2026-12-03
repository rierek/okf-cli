package tagwrite

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/tagvec"
)

func embeddingServer(t *testing.T, calls *int, header *string) tagvec.Endpoint {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		*header = r.Header.Get("Authorization")
		w.Write([]byte(`{"data":[{"index":0,"embedding":[1,2,3]},{"index":1,"embedding":[4,5,6]}]}`))
	}))
	t.Cleanup(srv.Close)
	return tagvec.Endpoint{URL: srv.URL, Model: "configured-model"}
}

func TestAutoEmbedNewTagsUsesTheConfiguredEndpointAndModel(t *testing.T) {
	var calls int
	var header string
	ep := embeddingServer(t, &calls, &header)
	root := t.TempDir()
	var out bytes.Buffer
	autoEmbedNewTags(&out, root, ep, []string{"alpha", "beta"})
	if out.String() != "auto-embedded 2 new tag(s) (configured-model)\n" || calls != 1 || header != "" {
		t.Fatalf("output %q, %d calls, Authorization %q", out.String(), calls, header)
	}
	if _, err := os.Stat(filepath.Join(root, ".tagvec", "tag_vectors.sqlite")); err != nil {
		t.Errorf("no store written: %v", err)
	}
	// the same tags again are cached: no request, no line
	out.Reset()
	autoEmbedNewTags(&out, root, ep, []string{"alpha", "beta"})
	if out.Len() != 0 || calls != 1 {
		t.Errorf("second run: output %q, %d calls; want nothing and no request", out.String(), calls)
	}
}

func TestAutoEmbedFailureIsOneWarningWithCauseAndRemedy(t *testing.T) {
	root := t.TempDir()
	for name, ep := range map[string]tagvec.Endpoint{
		"unreachable": {URL: "http://127.0.0.1:1/v1/embeddings", Model: "m"},
		"missing key": {URL: "http://127.0.0.1:1/v1/embeddings", Model: "m", KeyEnv: "OKF_TEST_TAG_KEY"},
	} {
		t.Setenv("OKF_TEST_TAG_KEY", "")
		var out bytes.Buffer
		autoEmbedNewTags(&out, root, ep, []string{"alpha"})
		cause := map[string]string{"unreachable": "connection refused", "missing key": "OKF_TEST_TAG_KEY not set"}[name]
		if strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "warning: auto-embed skipped for new tag(s) ("+cause+")") ||
			!strings.Contains(out.String(), "okf build-tagvec --produce") {
			t.Errorf("%s: output %q; want one warning naming %q and the remedy", name, out.String(), cause)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".tagvec")); !os.IsNotExist(err) {
		t.Errorf("a failed embedding wrote a store: %v", err)
	}
}
