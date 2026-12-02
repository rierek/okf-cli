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
	userConfig(t, "[embedding]\nendpoint = \"http://localhost:11434/v1/embeddings\"\nmodel = \"test-model\"\n")
	want := Endpoint{URL: "http://localhost:11434/v1/embeddings", Model: "test-model"}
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

func TestLoadEndpointKeyOverPlainHTTPOnlyToLoopback(t *testing.T) {
	for url, ok := range map[string]bool{
		"http://localhost:11434/v1/embeddings": true,
		"http://127.0.0.2:8080/v1":             true,
		"http://[::1]:8080/v1":                 true,
		"https://api.example.com/v1":           true,
		"http://embed.example.com/v1":          false,
		"http://192.168.1.5:11434/v1":          false,
	} {
		userConfig(t, "[embedding]\nendpoint = \""+url+"\"\nmodel = \"m\"\nkey_env = \"K\"\n")
		_, err := LoadEndpoint()
		if (err == nil) != ok {
			t.Errorf("%s with key_env: err %v, want ok=%v", url, err, ok)
		}
		if err != nil && (!strings.Contains(err.Error(), "key_env") || !strings.Contains(err.Error(), "endpoint")) {
			t.Errorf("%s: the message must name endpoint and key_env: %v", url, err)
		}
	}
	// without key_env nothing secret travels: plain http to a LAN host is allowed
	userConfig(t, "[embedding]\nendpoint = \"http://192.168.1.5:11434/v1\"\nmodel = \"m\"\n")
	if _, err := LoadEndpoint(); err != nil {
		t.Errorf("http without key_env: %v", err)
	}
}

func TestLoadEndpointRefusesUserinfo(t *testing.T) {
	userConfig(t, "[embedding]\nendpoint = \"https://user:pw-secret@api.example.com/v1\"\nmodel = \"m\"\n")
	_, err := LoadEndpoint()
	if err == nil || !strings.Contains(err.Error(), "endpoint") || strings.Contains(err.Error(), "pw-secret") {
		t.Errorf("err = %v; want a refusal naming endpoint without the password", err)
	}
}

func TestEmbedDoesNotFollowARedirectWithTheKey(t *testing.T) {
	var reached bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.Write([]byte(`{"data":[{"index":0,"embedding":[1]}]}`))
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirector.Close()
	t.Setenv("OKF_TEST_KEY", "tok")
	_, err := Embed(Endpoint{URL: redirector.URL, Model: "m", KeyEnv: "OKF_TEST_KEY"}, []string{"a"})
	if err == nil || err.Error() != "HTTP 302 Found" || reached {
		t.Errorf("err %v, target reached %v; want \"HTTP 302 Found\" and no second request", err, reached)
	}
}

func TestEmbedCapsTheResponseBody(t *testing.T) {
	old := maxResponseBytes
	maxResponseBytes = 1 << 10
	t.Cleanup(func() { maxResponseBytes = old })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"index":0,"embedding":[`))
		for range 1 << 12 {
			w.Write([]byte("0.5,"))
		}
		w.Write([]byte(`0.5]}]}`))
	}))
	defer srv.Close()
	if _, err := Embed(Endpoint{URL: srv.URL, Model: "m"}, []string{"a"}); err == nil || err.Error() != "malformed response" {
		t.Errorf("err = %v; want \"malformed response\" for a body over the cap", err)
	}
	maxResponseBytes = 1 << 20
	if vecs, err := Embed(Endpoint{URL: srv.URL, Model: "m"}, []string{"a"}); err != nil || len(vecs[0]) != (1<<12)+1 {
		t.Errorf("a body under the cap must pass: %v", err)
	}
}

func TestLoadEndpointRefusesNonStringValuesNamingTheKey(t *testing.T) {
	for _, key := range []string{"endpoint", "model", "key_env"} {
		cfg := map[string]string{"endpoint": "\"http://h/v1\"", "model": "\"m\"", "key_env": "\"K\""}
		cfg[key] = "5"
		userConfig(t, "[embedding]\nendpoint = "+cfg["endpoint"]+"\nmodel = "+cfg["model"]+"\nkey_env = "+cfg["key_env"]+"\n")
		_, err := LoadEndpoint()
		var e *okferr.Error
		if err == nil || !errorsAs(err, &e) || e.Kind.Code() != 2 || !strings.Contains(err.Error(), key+" must be a string") {
			t.Errorf("%s = 5: err %v; want exit 2 naming %s", key, err, key)
		}
	}
}
