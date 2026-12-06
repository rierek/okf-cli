package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rierek/okf-cli/go/internal/cli"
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
		{"okf_find", map[string]any{"query": "alpha", "limit": 10.0}, []string{"find", "--limit=10", "--json", "--", "alpha"}},
		{"okf_find", map[string]any{"query": "a", "where": "type = Runbook", "limit": 0.0},
			[]string{"find", "--where=type = Runbook", "--limit=0", "--json", "--", "a"}},
		{"okf_tags", map[string]any{"limit": 8.0}, []string{"tags", "--limit=8", "--json"}},
		{"okf_list", map[string]any{"root": "", "use_global": false}, []string{"list", "--json"}},
		{"okf_list", map[string]any{"root": "/r", "use_global": true, "where": "tag = x"},
			[]string{"--root=/r", "--global", "list", "--where=tag = x", "--json"}},
		{"okf_read", map[string]any{"path": "b/one"}, []string{"read", "--json", "--", "b/one"}},
		{"okf_read", map[string]any{"path": "b/one", "section": "A > B", "follow": 0.0, "max_tokens": 50.0, "inbound": true, "body_only": true},
			[]string{"read", "--section=A > B", "--follow=0", "--max-tokens=50", "--body-only", "--inbound", "--json", "--", "b/one"}},
		{"okf_read", map[string]any{"path": "p", "follow": nil, "max_tokens": nil}, []string{"read", "--json", "--", "p"}},
		{"okf_index", map[string]any{"bundle": "b", "full": true}, []string{"index", "--full", "--json", "--", "b"}},
		{"okf_prime", map[string]any{}, []string{"prime", "--compact", "--json"}},
		{"okf_wikilinks", map[string]any{"target": "b", "unresolved": true}, []string{"wikilinks", "--unresolved", "--json", "--", "b"}},
		{"okf_rename", map[string]any{"old": "a", "new": "b", "apply": true, "force": true},
			[]string{"rename", "--apply", "--force", "--json", "--", "a", "b"}},
		{"okf_ctx_list", map[string]any{"for_path": "b/one.md"}, []string{"ctx", "list", "--for=b/one.md", "--json"}},
		{"okf_ctx_show", map[string]any{"slug": "s"}, []string{"ctx", "show", "--json", "--", "s"}},
		{"okf_refs", map[string]any{"path": "p", "scan_root": "/s"}, []string{"refs", "--scan-root=/s", "--json", "--", "p"}},
		{"okf_sync_export", map[string]any{"concept": "c", "block_id": "k"}, []string{"sync-export", "--json", "--", "c", "k"}},
		{"okf_sync_insert", map[string]any{"consumer": "x", "concept": "c", "block_id": "k", "apply": true},
			[]string{"sync-insert", "--apply", "--json", "--", "x", "c", "k"}},
		{"okf_sync_status", map[string]any{"target": "t", "source": "s", "block": "k"},
			[]string{"sync-status", "--source=s", "--block=k", "--json", "--", "t"}},
		{"okf_sync_update", map[string]any{"apply": true, "force": true}, []string{"sync-update", "--apply", "--force", "--json"}},
		{"okf_build_semantic_index", map[string]any{}, []string{"build-semantic-index", "--json"}},
		// a value that looks like an option stays a value
		{"okf_sync_update", map[string]any{"target": "--apply"}, []string{"sync-update", "--json", "--", "--apply"}},
		{"okf_find", map[string]any{"query": "--limit=1", "where": "--x", "limit": 10.0}, []string{"find", "--where=--x", "--limit=10", "--json", "--", "--limit=1"}},
		{"okf_list", map[string]any{"root": "-r"}, []string{"--root=-r", "list", "--json"}},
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

// surface is the fixed expectation of every tool's input schema: `name:type` is an optional
// parameter with the default `=value`, `name!:type` a required one. Every tool also takes root
// (string, "") and use_global (boolean, false).
var surface = map[string][]string{
	"okf_find":                 {"query!:string", "limit:integer=10", "where:string="},
	"okf_read":                 {"path!:string", "section:string=", "frontmatter_only:boolean=false", "body_only:boolean=false", "follow:integer|null=null", "inbound:boolean=false", "max_tokens:integer|null=null"},
	"okf_toc":                  {"path!:string"},
	"okf_index":                {"bundle:string=", "full:boolean=false"},
	"okf_list":                 {"where:string="},
	"okf_check":                {"target:string="},
	"okf_reindex":              {"target!:string"},
	"okf_refs":                 {"path!:string", "scan_root:string="},
	"okf_rename":               {"old!:string", "new!:string", "apply:boolean=false", "force:boolean=false"},
	"okf_ctx_list":             {"for_path:string="},
	"okf_ctx_show":             {"slug!:string"},
	"okf_wikilinks":            {"target:string=", "unresolved:boolean=false"},
	"okf_tags":                 {"query:string=", "limit:integer=8"},
	"okf_build_index":          {},
	"okf_build_semantic_index": {},
	"okf_prime":                {},
	"okf_info":                 {},
	"okf_sync_export":          {"concept!:string", "block_id!:string"},
	"okf_sync_insert":          {"consumer!:string", "concept!:string", "block_id!:string", "apply:boolean=false"},
	"okf_sync_status":          {"target:string=", "source:string=", "block:string="},
	"okf_sync_update":          {"target:string=", "source:string=", "block:string=", "apply:boolean=false", "force:boolean=false"},
}

func TestToolSurface(t *testing.T) {
	res, err := connect(t, New("okf", defaultMaxChars)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != len(surface) {
		t.Fatalf("%d tools, want %d", len(res.Tools), len(surface))
	}
	for _, tl := range res.Tools {
		want, ok := surface[tl.Name]
		if !ok {
			t.Errorf("unexpected tool %s", tl.Name)
			continue
		}
		if strings.TrimSpace(tl.Description) == "" {
			t.Errorf("%s has no description", tl.Name)
		}
		var s struct {
			Required   []string
			Properties map[string]struct {
				Type    any
				AnyOf   []struct{ Type string }
				Default any `json:"default"`
			}
		}
		raw, _ := json.Marshal(tl.InputSchema)
		json.Unmarshal(raw, &s)
		got, wantRequired := map[string]string{}, []string{}
		for name, p := range s.Properties {
			typ := fmt.Sprint(p.Type)
			if len(p.AnyOf) == 2 {
				typ = p.AnyOf[0].Type + "|" + p.AnyOf[1].Type
			}
			got[name] = typ
			if p.Default != nil || typ == "integer|null" {
				got[name] += "=" + fmt.Sprint(p.Default)
				if p.Default == nil {
					got[name] = typ + "=null"
				}
			}
		}
		expect := map[string]string{"root": "string=", "use_global": "boolean=false"}
		for _, e := range want {
			name, rest, _ := strings.Cut(e, ":")
			if strings.HasSuffix(name, "!") {
				name = strings.TrimSuffix(name, "!")
				wantRequired = append(wantRequired, name)
			}
			expect[name] = rest
		}
		if !reflect.DeepEqual(got, expect) {
			t.Errorf("%s properties\n got %v\nwant %v", tl.Name, got, expect)
		}
		slices.Sort(s.Required)
		slices.Sort(wantRequired)
		if !slices.Equal(s.Required, wantRequired) && !(len(s.Required) == 0 && len(wantRequired) == 0) {
			t.Errorf("%s required %v, want %v", tl.Name, s.Required, wantRequired)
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
	if string(argv) != "--root=/r\nlist\n--where=x\n--json" {
		t.Errorf("argv %q", argv)
	}
}

func TestEnvelopeFailureWithResultKeepsError(t *testing.T) {
	cs, _ := fake(t, `{"command":"check","ok":false,"data":{"findings":[1]},"warnings":[],"next":null,"error":{"kind":"findings","code":1,"message":"1 finding"}}`, "", "1", 1000)
	res := call(t, cs, "okf_check", nil)
	got := structured(t, res)
	if res.IsError || got["data"] == nil || got["error"].(map[string]any)["kind"] != "findings" {
		t.Fatalf("got %v", got)
	}
}

func TestEnvelopeFailureWithoutResultIsToolError(t *testing.T) {
	cs, _ := fake(t, `{"command":"toc","ok":false,"data":null,"warnings":[],"next":null,"error":{"kind":"not_found","code":4,"message":"no such page"}}`, "", "3", 1000)
	res := call(t, cs, "okf_toc", map[string]any{"path": "x"})
	if !res.IsError || !strings.Contains(textOf(res), "not_found: no such page") {
		t.Fatalf("got %v", textOf(res))
	}
}

// The next step of the envelope reaches the client; null stays out of the result.
func TestNextStepForwarded(t *testing.T) {
	cs, _ := fake(t, `{"command":"list","ok":true,"data":[],"warnings":[],"next":"okf read <path>","error":null}`, "", "", 1000)
	if got := structured(t, call(t, cs, "okf_list", nil)); got["next"] != "okf read <path>" {
		t.Errorf("next = %v", got["next"])
	}
	cs, _ = fake(t, `{"command":"list","ok":true,"data":[],"warnings":[],"next":null,"error":null}`, "", "", 1000)
	if got := structured(t, call(t, cs, "okf_list", nil)); got["next"] != nil {
		t.Errorf("null next forwarded: %v", got["next"])
	}
	cs, _ = fake(t, `{"command":"check","ok":false,"data":[1],"warnings":[],"next":"okf rule x","error":{"kind":"findings","code":1,"message":"m"}}`, "", "1", 1000)
	if got := structured(t, call(t, cs, "okf_check", nil)); got["next"] != "okf rule x" || got["error"] == nil {
		t.Errorf("failed call with result: %v", got)
	}
}

func TestExitCodeNeverDecidesSuccess(t *testing.T) {
	cs, _ := fake(t, `{"command":"info","ok":true,"data":"d","warnings":[],"next":null,"error":null}`, "", "3", 1000)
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
	out := `{"command":"list","ok":true,"data":"` + strings.Repeat("é", 100) + `","warnings":[],"next":null,"error":null}`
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

func TestCaptureIsCappedAndStderrClipped(t *testing.T) {
	out := `{"command":"list","ok":true,"data":"` + strings.Repeat("x", 500) + `","warnings":[],"next":null,"error":null}`
	cs, _ := fake(t, out, "", "", 10)
	if msg := textOf(call(t, cs, "okf_list", nil)); !strings.Contains(msg, "produced more than 10 characters") {
		t.Errorf("got %q", msg)
	}
	cs, _ = fake(t, "not json", strings.Repeat("e", 5000), "3", 100000)
	if msg := textOf(call(t, cs, "okf_info", nil)); len(msg) > 1200 || !strings.Contains(msg, "eee…") {
		t.Errorf("stderr not clipped: %d bytes", len(msg))
	}
	var c capped
	c.max = 5
	if n, err := c.Write([]byte("abcdefgh")); n != 8 || err != nil || c.buf.String() != "abcde" || !c.cut {
		t.Errorf("capped write: %d %v %q", n, err, c.buf.String())
	}
}

// The defaults of the schema reach argv: the SDK fills them in before the handler runs.
func TestSchemaDefaultsReachArgv(t *testing.T) {
	cs, argvFile := fake(t, `{"command":"find","ok":true,"data":[],"warnings":[],"next":null,"error":null}`, "", "", 1000)
	call(t, cs, "okf_find", map[string]any{"query": "x"})
	if argv, _ := os.ReadFile(argvFile); string(argv) != "find\n--limit=10\n--json\n--\nx" {
		t.Errorf("argv %q", argv)
	}
}

// A client that cancels a call must not kill a write half way; it still ends a read.
func TestCancelledCallKillsReadsNotWrites(t *testing.T) {
	exe, _ := os.Executable()
	t.Setenv("FAKE_OKF_STDOUT", `{"command":"x","ok":true,"data":1,"warnings":[],"next":null,"error":null}`)
	t.Setenv("FAKE_OKF_ARGV", filepath.Join(t.TempDir(), "argv"))
	cx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := run(cx, exe, 1000, toolNamed(t, "okf_rename"), map[string]any{"old": "a", "new": "b"}); err != nil {
		t.Errorf("write tool cancelled: %v", err)
	}
	if _, err := run(cx, exe, 1000, toolNamed(t, "okf_list"), nil); err == nil {
		t.Error("read tool survived a cancelled context")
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

// everyTool is one valid call per tool, against miniCatalogue.
var everyTool = map[string]map[string]any{
	"okf_find": {"query": "one"}, "okf_read": {"path": "b/one"}, "okf_toc": {"path": "b/one"},
	"okf_index": {"bundle": "b"}, "okf_list": {"where": "type = Runbook"}, "okf_check": {},
	"okf_reindex": {"target": "b"}, "okf_refs": {"path": "b/one.md"},
	"okf_rename": {"old": "b/one.md", "new": "b/uno.md"}, "okf_ctx_list": {}, "okf_ctx_show": {"slug": "none"},
	"okf_wikilinks": {}, "okf_tags": {"query": "alp"}, "okf_build_index": {}, "okf_build_semantic_index": {},
	"okf_prime": {}, "okf_info": {}, "okf_sync_export": {"concept": "b/one.md", "block_id": "blk"},
	"okf_sync_insert": {"consumer": "b/two.md", "concept": "b/one.md", "block_id": "blk"},
	"okf_sync_status": {}, "okf_sync_update": {},
}

// TestStdioHandshakeAndBoundaryCalls starts `okf mcp` as a client does: a child process on stdio,
// working directory inside a catalogue, no root given.
func TestStdioHandshakeAndBoundaryCalls(t *testing.T) {
	bin, root := realOkf(t), miniCatalogue(t)
	t.Setenv("HOME", t.TempDir()) // no user config: the catalogue is found by the marker alone
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("VOYAGE_API_KEY", "") // okf_build_semantic_index must not reach a network
	cmd := exec.Command(bin, "mcp")
	cmd.Dir = root
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if info := cs.InitializeResult().ServerInfo; info.Name != "okf" || info.Version != cli.Version {
		t.Errorf("serverInfo = %q %q, want okf %q", info.Name, info.Version, cli.Version)
	}
	if tl, err := cs.ListTools(context.Background(), nil); err != nil || len(tl.Tools) != 21 {
		t.Fatalf("tools/list: %v %v", tl, err)
	}
	// every tool once: the CLI parser must accept the argv, whatever the command answers
	if len(everyTool) != len(tools) {
		t.Fatalf("everyTool has %d entries for %d tools", len(everyTool), len(tools))
	}
	for name, args := range everyTool {
		res := call(t, cs, name, args)
		msg := textOf(res) // an error text, or the data of a result: only the former can be a parser answer
		if !res.IsError {
			msg = fmt.Sprint(structured(t, res)["error"])
		}
		for _, bad := range []string{"usage:", "invalid_input", "did not print one JSON envelope", "could not run"} {
			if strings.Contains(msg, bad) {
				t.Errorf("%s: %q in %s", name, bad, msg)
			}
		}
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
	// follow 1 returns the page and its neighbours as data.nodes; follow 0 the plain page
	res = call(t, cs, "okf_read", map[string]any{"path": "b/index", "follow": 1})
	if res.IsError || !strings.Contains(textOf(res), `"nodes"`) || !strings.Contains(textOf(res), `"path":"b/one"`) {
		t.Fatalf("okf_read follow 1: %v", textOf(res))
	}
	res = call(t, cs, "okf_read", map[string]any{"path": "b/one", "follow": 0})
	if res.IsError || strings.Contains(textOf(res), `"nodes"`) || !strings.Contains(textOf(res), "type: Runbook") {
		t.Fatalf("okf_read follow 0: %v", textOf(res))
	}
	// a target that looks like an option is a path, never `--apply`
	res = call(t, cs, "okf_sync_update", map[string]any{"target": "--apply"})
	if strings.Contains(textOf(res), `"applied":true`) {
		t.Fatalf("okf_sync_update target=--apply wrote: %v", textOf(res))
	}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// serveInput runs the server on input, closed at once after its last line, and returns the ids of the
// replies, sorted, and the number of tools of the tools/list replies.
func serveInput(t *testing.T, lines ...string) (ids []string, toolCount int) {
	t.Helper()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- serve(context.Background(), "okf", &mcp.IOTransport{
			Reader: io.NopCloser(strings.NewReader(strings.Join(lines, "\n") + "\n")), Writer: nopWriteCloser{&out}})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server still running after the end of its input")
	}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Result struct {
				Tools []json.RawMessage `json:"tools"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("reply %q: %v", line, err)
		}
		ids = append(ids, string(m.ID))
		toolCount += len(m.Result.Tools)
	}
	slices.Sort(ids)
	return ids, toolCount
}

const (
	initializeLine  = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"po","version":"0"}}}`
	initializedLine = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	toolsListLine   = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
)

// A client may pipe its requests and close stdin at once: every request read before the end of the
// input still gets its reply.
func TestRepliesSurviveEndOfInput(t *testing.T) {
	ids, toolCount := serveInput(t, initializeLine, initializedLine, toolsListLine)
	if !slices.Equal(ids, []string{"1", "2"}) || toolCount != len(tools) {
		t.Fatalf("reply ids %v with %d tools, want [1 2] with %d", ids, toolCount, len(tools))
	}
}

// Two requests with one id (a client bug) must not keep the server waiting for a reply it never writes.
func TestDuplicateRequestIdDoesNotHangAtEndOfInput(t *testing.T) {
	ids, _ := serveInput(t, initializeLine, initializedLine, toolsListLine, toolsListLine)
	if len(ids) < 2 || ids[0] != "1" {
		t.Fatalf("reply ids %v, want the replies of the initialize and the tools/list", ids)
	}
}
