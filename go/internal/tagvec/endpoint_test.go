package tagvec

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

func userConfig(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if content == "" {
		return
	}
	if err := os.MkdirAll(filepath.Join(dir, "okf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "okf", "config.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadEndpointDefaultAndConfigured(t *testing.T) {
	userConfig(t, "root = \"/tmp\"\n")
	if ep, err := LoadEndpoint(); err != nil || ep != DefaultEndpoint {
		t.Fatalf("no [embedding]: %+v, %v; want the Voyage default", ep, err)
	}
	userConfig(t, "[embedding]\nendpoint = \"http://localhost:11434/v1/embeddings\"\nmodel = \"bge-m3\"\n")
	want := Endpoint{URL: "http://localhost:11434/v1/embeddings", Model: "bge-m3"}
	if ep, err := LoadEndpoint(); err != nil || ep != want {
		t.Fatalf("configured: %+v, %v; want %+v (no key_env)", ep, err, want)
	}
}

func TestLoadEndpointRefusesBadSettingsWithExit2(t *testing.T) {
	for name, tc := range map[string]struct{ config, mention string }{
		"key value":  {"[embedding]\nendpoint = \"http://h/v1\"\nmodel = \"m\"\napi_key = \"sk-secret-1234\"\n", "api_key"},
		"not a URL":  {"[embedding]\nendpoint = \"ftp://h/v1\"\nmodel = \"m\"\n", "endpoint"},
		"no host":    {"[embedding]\nendpoint = \"http://\"\nmodel = \"m\"\n", "endpoint"},
		"no model":   {"[embedding]\nendpoint = \"http://h/v1\"\n", "model"},
		"no section": {"embedding = \"x\"\n", "[embedding]"},
	} {
		userConfig(t, tc.config)
		_, err := LoadEndpoint()
		var e *okferr.Error
		if err == nil || !errorsAs(err, &e) || e.Kind.Code() != 2 || !strings.Contains(err.Error(), tc.mention) {
			t.Errorf("%s: err %v; want exit 2 naming %q", name, err, tc.mention)
		}
		if err != nil && strings.Contains(err.Error(), "sk-secret") {
			t.Errorf("%s: the message prints the value: %v", name, err)
		}
	}
	userConfig(t, "[embedding]\nendpoint = \"http://h/v1\"\nmodel = \"m\"\napi_key = \"x\"\n")
	if _, err := LoadEndpoint(); err == nil || !strings.Contains(err.Error(), "key_env") {
		t.Errorf("the message must say to name an environment variable in key_env: %v", err)
	}
}

func errorsAs(err error, target **okferr.Error) bool {
	e, ok := err.(*okferr.Error)
	*target = e
	return ok
}

// serve answers embedding requests, records the last one and returns the vectors out of order.
func serve(t *testing.T, got *http.Request, body *map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = *r.Clone(r.Context())
		_ = json.NewDecoder(r.Body).Decode(body)
		w.Write([]byte(`{"data":[{"index":1,"embedding":[0.5,0.25]},{"index":0,"embedding":[1,2]}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestEmbedSendsOpenAIRequestAndKeepsInputOrder(t *testing.T) {
	var got http.Request
	var body map[string]any
	srv := serve(t, &got, &body)
	t.Setenv("OKF_TEST_KEY", "tok")
	vecs, err := Embed(Endpoint{URL: srv.URL, Model: "m1", KeyEnv: "OKF_TEST_KEY"}, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(vecs[0], []float32{1, 2}) || !slices.Equal(vecs[1], []float32{0.5, 0.25}) {
		t.Errorf("vectors = %v; want index order [1 2] then [0.5 0.25]", vecs)
	}
	if got.Header.Get("Authorization") != "Bearer tok" || got.Method != http.MethodPost {
		t.Errorf("request %s, Authorization %q; want POST with the bearer key", got.Method, got.Header.Get("Authorization"))
	}
	if body["model"] != "m1" || len(body) != 2 || !slices.Equal(anyStrings(body["input"]), []string{"a", "b"}) {
		t.Errorf("body = %v; want exactly model and input", body)
	}
}

func anyStrings(v any) (out []string) {
	for _, s := range v.([]any) {
		out = append(out, s.(string))
	}
	return
}

func TestEmbedWithoutKeyEnvSendsNoAuthorization(t *testing.T) {
	var got http.Request
	var body map[string]any
	srv := serve(t, &got, &body)
	t.Setenv("OKF_TEST_KEY", "tok") // set, but not named
	if _, err := Embed(Endpoint{URL: srv.URL, Model: "m"}, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if h := got.Header.Get("Authorization"); h != "" {
		t.Errorf("Authorization = %q; want none", h)
	}
}

func TestEmbedWithUnsetKeyEnvFailsBeforeAnyRequest(t *testing.T) {
	var got http.Request
	var body map[string]any
	srv := serve(t, &got, &body)
	t.Setenv("OKF_TEST_KEY", "")
	ep := Endpoint{URL: srv.URL, Model: "m", KeyEnv: "OKF_TEST_KEY"}
	if ep.MissingKey() != "OKF_TEST_KEY" {
		t.Errorf("MissingKey = %q", ep.MissingKey())
	}
	if _, err := Embed(ep, []string{"a"}); err == nil || err.Error() != "OKF_TEST_KEY not set" || got.Method != "" {
		t.Errorf("err %v, request method %q; want \"OKF_TEST_KEY not set\" and no request", err, got.Method)
	}
	if _, err := EmbedQuery(ep, "q"); err == nil {
		t.Error("EmbedQuery without the key succeeded")
	}
}

func TestEmbedQueryReturnsTheFirstVector(t *testing.T) {
	var got http.Request
	var body map[string]any
	srv := serve(t, &got, &body)
	vec, err := EmbedQuery(Endpoint{URL: srv.URL, Model: "m"}, "q")
	if err != nil || !slices.Equal(vec, []float64{1, 2}) {
		t.Errorf("vector %v, err %v; want [1 2]", vec, err)
	}
}
