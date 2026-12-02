package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The test binary doubles as the okf executable of the envelope tests: with FAKE_OKF_STDOUT set it
// records its argv, prints the canned stdout and stderr and exits with FAKE_OKF_EXIT.
func TestMain(m *testing.M) {
	if out, ok := os.LookupEnv("FAKE_OKF_STDOUT"); ok {
		os.WriteFile(os.Getenv("FAKE_OKF_ARGV"), []byte(strings.Join(os.Args[1:], "\n")), 0o644)
		os.Stdout.WriteString(out)
		os.Stderr.WriteString(os.Getenv("FAKE_OKF_STDERR"))
		os.Exit(map[string]int{"": 0, "1": 1, "3": 3}[os.Getenv("FAKE_OKF_EXIT")])
	}
	os.Exit(m.Run())
}

func toolNamed(t *testing.T, name string) tool {
	t.Helper()
	for _, tl := range tools {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("no tool %s", name)
	return tool{}
}

func TestArgv(t *testing.T) {
	cases := []struct {
		tool string
		args map[string]any
		want []string
	}{
		{"okf_find", map[string]any{"query": "alpha"}, []string{"find", "alpha", "--limit", "10", "--json"}},
		{"okf_find", map[string]any{"query": "a", "where": "type = Runbook", "limit": 0.0},
			[]string{"find", "a", "--where", "type = Runbook", "--limit", "0", "--json"}},
		{"okf_tags", map[string]any{}, []string{"tags", "--limit", "8", "--json"}},
		{"okf_list", map[string]any{"root": "", "use_global": false}, []string{"list", "--json"}},
		{"okf_list", map[string]any{"root": "/r", "use_global": true, "where": "tag = x"},
			[]string{"--root", "/r", "--global", "list", "--where", "tag = x", "--json"}},
		{"okf_read", map[string]any{"path": "b/one"}, []string{"read", "b/one", "--json"}},
		{"okf_read", map[string]any{"path": "b/one", "section": "A > B", "follow": 0.0, "max_tokens": 50.0, "inbound": true, "body_only": true},
			[]string{"read", "b/one", "--section", "A > B", "--follow", "0", "--max-tokens", "50", "--body-only", "--inbound", "--json"}},
		{"okf_read", map[string]any{"path": "p", "follow": nil, "max_tokens": nil}, []string{"read", "p", "--json"}},
		{"okf_index", map[string]any{"bundle": "b", "full": true}, []string{"index", "b", "--full", "--json"}},
		{"okf_prime", map[string]any{}, []string{"prime", "--compact", "--json"}},
		{"okf_wikilinks", map[string]any{"target": "b", "unresolved": true}, []string{"wikilinks", "b", "--unresolved", "--json"}},
		{"okf_rename", map[string]any{"old": "a", "new": "b", "apply": true, "force": true},
			[]string{"rename", "a", "b", "--apply", "--force", "--json"}},
		{"okf_ctx_list", map[string]any{"for_path": "b/one.md"}, []string{"ctx", "list", "--for", "b/one.md", "--json"}},
		{"okf_ctx_show", map[string]any{"slug": "s"}, []string{"ctx", "show", "s", "--json"}},
		{"okf_refs", map[string]any{"path": "p", "scan_root": "/s"}, []string{"refs", "p", "--scan-root", "/s", "--json"}},
		{"okf_sync_export", map[string]any{"concept": "c", "block_id": "k"}, []string{"sync-export", "c", "k", "--json"}},
		{"okf_sync_insert", map[string]any{"consumer": "x", "concept": "c", "block_id": "k", "apply": true},
			[]string{"sync-insert", "x", "c", "k", "--apply", "--json"}},
		{"okf_sync_status", map[string]any{"target": "t", "source": "s", "block": "k"},
			[]string{"sync-status", "t", "--source", "s", "--block", "k", "--json"}},
		{"okf_sync_update", map[string]any{"apply": true, "force": true}, []string{"sync-update", "--apply", "--force", "--json"}},
		{"okf_build_semantic_index", map[string]any{}, []string{"build-semantic-index", "--json"}},
	}
	for _, c := range cases {
		if got := toolNamed(t, c.tool).argv(c.args); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %v:\n got %q\nwant %q", c.tool, c.args, got, c.want)
		}
	}
}

func connect(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestToolSurface(t *testing.T) {
	res, err := connect(t, New("okf", defaultMaxChars)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != 21 {
		t.Fatalf("%d tools, want 21", len(res.Tools))
	}
	byName := map[string]*mcp.Tool{}
	for _, tl := range res.Tools {
		byName[tl.Name] = tl
		if strings.TrimSpace(tl.Description) == "" {
			t.Errorf("%s has no description", tl.Name)
		}
	}
	required := map[string][]string{
		"okf_find": {"query"}, "okf_read": {"path"}, "okf_toc": {"path"}, "okf_reindex": {"target"},
		"okf_rename": {"old", "new"}, "okf_ctx_show": {"slug"}, "okf_sync_insert": {"consumer", "concept", "block_id"},
		"okf_list": nil, "okf_prime": nil, "okf_index": nil, "okf_tags": nil,
	}
	for name, want := range required {
		var s struct {
			Required   []string
			Properties map[string]struct{ Default any }
		}
		raw, _ := json.Marshal(byName[name].InputSchema)
		json.Unmarshal(raw, &s)
		if !slices.Equal(s.Required, want) {
			t.Errorf("%s required %v, want %v", name, s.Required, want)
		}
		if _, ok := s.Properties["root"]; !ok {
			t.Errorf("%s has no root", name)
		}
	}
	for name, want := range map[string]string{"okf_find": `where="type = Runbook`, "okf_list": `where="type = Runbook`,
		"okf_rename": "dry-run", "okf_sync_update": "dry-run"} {
		if !strings.Contains(byName[name].Description, want) {
			t.Errorf("%s description lacks %q", name, want)
		}
	}
}

func fake(t *testing.T, stdout, stderr, exit string, maxChars int) (*mcp.ClientSession, string) {
	t.Helper()
	exe, _ := os.Executable()
	argvFile := filepath.Join(t.TempDir(), "argv")
	t.Setenv("FAKE_OKF_STDOUT", stdout)
	t.Setenv("FAKE_OKF_STDERR", stderr)
	t.Setenv("FAKE_OKF_EXIT", exit)
	t.Setenv("FAKE_OKF_ARGV", argvFile)
	return connect(t, New(exe, maxChars)), argvFile
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func textOf(res *mcp.CallToolResult) string { return res.Content[0].(*mcp.TextContent).Text }

func structured(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(res.StructuredContent)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestEnvelopeSuccessReturnsDataAndWarningsOnly(t *testing.T) {
	cs, argvFile := fake(t, `{"command":"list","ok":true,"data":[{"path":"b/one.md"}],"warnings":["w"],"error":null}`, "", "", 1000)
	res := call(t, cs, "okf_list", map[string]any{"root": "/r", "where": "x"})
	if res.IsError || !reflect.DeepEqual(structured(t, res), map[string]any{
		"data": []any{map[string]any{"path": "b/one.md"}}, "warnings": []any{"w"}}) {
		t.Fatalf("got %v", res)
	}
	argv, _ := os.ReadFile(argvFile)
	if string(argv) != "--root\n/r\nlist\n--where\nx\n--json" {
		t.Errorf("argv %q", argv)
	}
}

func TestEnvelopeFailureWithResultKeepsError(t *testing.T) {
	cs, _ := fake(t, `{"command":"check","ok":false,"data":{"findings":[1]},"warnings":[],"error":{"kind":"findings","code":1,"message":"1 finding"}}`, "", "1", 1000)
	res := call(t, cs, "okf_check", nil)
	got := structured(t, res)
	if res.IsError || got["data"] == nil || got["error"].(map[string]any)["kind"] != "findings" {
		t.Fatalf("got %v", got)
	}
}

func TestEnvelopeFailureWithoutResultIsToolError(t *testing.T) {
	cs, _ := fake(t, `{"command":"toc","ok":false,"data":null,"warnings":[],"error":{"kind":"not_found","code":4,"message":"no such page"}}`, "", "3", 1000)
	res := call(t, cs, "okf_toc", map[string]any{"path": "x"})
	if !res.IsError || !strings.Contains(textOf(res), "not_found: no such page") {
		t.Fatalf("got %v", textOf(res))
	}
}

func TestExitCodeNeverDecidesSuccess(t *testing.T) {
	cs, _ := fake(t, `{"command":"info","ok":true,"data":"d","warnings":[],"error":null}`, "", "3", 1000)
	if res := call(t, cs, "okf_info", nil); res.IsError {
		t.Fatalf("exit 3 with ok envelope failed: %v", textOf(res))
	}
}

func TestStdoutWithoutEnvelopeNamesExitAndStderr(t *testing.T) {
	cs, _ := fake(t, "not json", "boom\n", "3", 1000)
	res := call(t, cs, "okf_info", nil)
	if !res.IsError || !strings.Contains(textOf(res), "exit 3") || !strings.Contains(textOf(res), "boom") {
		t.Fatalf("got %v", textOf(res))
	}
}

func TestResultOverTheCeilingIsAnErrorNamingTheRemedy(t *testing.T) {
	out := `{"command":"list","ok":true,"data":"` + strings.Repeat("é", 100) + `","warnings":[],"error":null}`
	n := utf8.RuneCountInString(out) // characters, not bytes
	cs, _ := fake(t, out, "", "", n-1)
	res := call(t, cs, "okf_list", nil)
	msg := textOf(res)
	if want := fmt.Sprintf("okf list produced %d characters, over the %d character budget", n, n-1); !res.IsError || !strings.Contains(msg, want) || !strings.Contains(msg, "Narrow the call") {
		t.Fatalf("got %q", msg)
	}
	cs, _ = fake(t, out, "", "", n)
	if call(t, cs, "okf_list", nil).IsError {
		t.Fatal("a result at the ceiling must pass")
	}
}

var (
	buildOnce sync.Once
	okfBin    string
	buildErr  error
)

// realOkf builds the okf binary once for the tests that cross the process boundary.
func realOkf(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "okf-mcp-test")
		if err != nil {
			buildErr = err
			return
		}
		okfBin = filepath.Join(dir, "okf")
		if out, err := exec.Command("go", "build", "-o", okfBin, "../../cmd/okf").CombinedOutput(); err != nil {
			buildErr = &exec.ExitError{Stderr: out}
		}
	})
	if buildErr != nil {
		t.Fatalf("building okf: %v %s", buildErr, buildErr.(*exec.ExitError).Stderr)
	}
	return okfBin
}

func miniCatalogue(t *testing.T) string {
	root := t.TempDir()
	for rel, body := range map[string]string{
		"b/one.md":   "---\ntype: Runbook\ntitle: One\ndescription: first\ntags: [alpha]\n---\n# One\n",
		"b/two.md":   "---\ntype: Runbook\ntitle: Two\ndescription: second\ntags: [beta]\n---\n# Two\n",
		".okf.toml":  "",
		"b/index.md": "# B\n\nSee [One](one.md).\n",
	} {
		os.MkdirAll(filepath.Join(root, filepath.Dir(rel)), 0o755)
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestStdioHandshakeAndBoundaryCalls starts `okf mcp` as a client does: a child process on stdio,
// working directory inside a catalogue, no root given.
func TestStdioHandshakeAndBoundaryCalls(t *testing.T) {
	bin, root := realOkf(t), miniCatalogue(t)
	t.Setenv("HOME", t.TempDir()) // no user config: the catalogue is found by the marker alone
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cmd := exec.Command(bin, "mcp")
	cmd.Dir = root
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if info := cs.InitializeResult().ServerInfo; info.Name != "okf" {
		t.Errorf("server name %q", info.Name)
	}
	if tl, err := cs.ListTools(context.Background(), nil); err != nil || len(tl.Tools) != 21 {
		t.Fatalf("tools/list: %v %v", tl, err)
	}
	if res := call(t, cs, "okf_prime", nil); res.IsError || structured(t, res)["data"] == nil {
		t.Fatalf("okf_prime: %v", textOf(res))
	}
	res := call(t, cs, "okf_list", map[string]any{"where": "type = Runbook"})
	if res.IsError || !strings.Contains(textOf(res), `"path":"b/one"`) || !strings.Contains(textOf(res), `"path":"b/two"`) {
		t.Fatalf("okf_list: %v", textOf(res))
	}
	res = call(t, cs, "okf_toc", map[string]any{"path": "b/missing.md"})
	if !res.IsError || !strings.Contains(textOf(res), "okf toc failed: not_found") {
		t.Fatalf("okf_toc: %v", textOf(res))
	}
	res = call(t, cs, "okf_read", map[string]any{"path": "b/one", "follow": 0})
	if res.IsError || !strings.Contains(textOf(res), "type: Runbook") {
		t.Fatalf("okf_read: %v", textOf(res))
	}
}
