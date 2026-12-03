package commands_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// runEnvelope is `okf <args> --json`: the exit code and the decoded envelope.
func runEnvelope(t *testing.T, root string, args ...string) (int, map[string]any) {
	t.Helper()
	parsed, err := testApp().Parse(append(args, "--json"))
	if err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	var out bytes.Buffer
	saved := stdio.Writer
	stdio.Writer = &out
	defer func() { stdio.Writer = saved }()
	rc := envelope.Run(args[0], func() (any, error) { return parsed.Handler(root, parsed.Args) })
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("envelope %q: %v", out.String(), err)
	}
	return rc, doc
}

func embeddingConfig(t *testing.T, section string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	write(t, dir, "okf/config.toml", section)
}

func warnings(doc map[string]any) []string {
	var out []string
	for _, w := range doc["warnings"].([]any) {
		out = append(out, w.(string))
	}
	return out
}

func TestBuildSemanticIndexSkipsWithTheNamedKeyVariable(t *testing.T) {
	embeddingConfig(t, "[embedding]\nendpoint = \"http://127.0.0.1:1/v1/embeddings\"\nmodel = \"m\"\nkey_env = \"OKF_TEST_EMBED_KEY\"\n")
	t.Setenv("OKF_TEST_EMBED_KEY", "")
	root := t.TempDir()
	write(t, root, "b/c.md", note+"text\n")
	rc, doc := runEnvelope(t, root, "build-semantic-index")
	if rc != 0 {
		t.Fatalf("exit %d, want 0", rc)
	}
	if w := warnings(doc); len(w) != 1 || !strings.HasPrefix(w[0], "semantic index build skipped (OKF_TEST_EMBED_KEY not set)") {
		t.Errorf("warnings = %q; want the skip note naming OKF_TEST_EMBED_KEY", w)
	}
	if _, err := os.Stat(filepath.Join(root, ".tagvec")); !os.IsNotExist(err) {
		t.Errorf("the skipped build wrote a store: %v", err)
	}
}

func TestBuildSemanticIndexWithoutKeyEnvSendsNoAuthorization(t *testing.T) {
	var header string
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		header = r.Header.Get("Authorization")
		w.Write([]byte(`{"data":[{"index":0,"embedding":[0.5,0.5]}]}`))
	}))
	defer srv.Close()
	embeddingConfig(t, "[embedding]\nendpoint = \""+srv.URL+"/v1/embeddings\"\nmodel = \"m\"\n")
	t.Setenv("VOYAGE_API_KEY", "must-not-be-sent")
	root := t.TempDir()
	write(t, root, "b/c.md", note+"text\n")
	rc, doc := runEnvelope(t, root, "build-semantic-index")
	if rc != 0 || calls != 1 || header != "" {
		t.Fatalf("exit %d, %d calls, Authorization %q; want exit 0, one call, no header (warnings %q)", rc, calls, header, warnings(doc))
	}
	if data := doc["data"].(map[string]any); data["embedded"].(float64) != 1 {
		t.Errorf("data = %v; want one embedded concept", data)
	}
}
