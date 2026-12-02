package install

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testExe = "/opt/homebrew/opt/okf/bin/okf"

const legacyArgs = `["run","--with","mcp<2","/old/okf/mcp/okf_mcp.py"]`

// home is a throwaway HOME with a PATH that holds only the fake openclaw CLI: no uv, no claude,
// no codex. The fake appends its arguments, one per line, to the returned log.
func home(t *testing.T) (c *ctx, log string) {
	t.Helper()
	h, bin := t.TempDir(), t.TempDir()
	log = filepath.Join(t.TempDir(), "openclaw.log")
	write(t, filepath.Join(bin, "openclaw"), "#!/bin/sh\nprintf '%s\\n' \"$@\" >> "+log+"\n")
	if err := os.Chmod(filepath.Join(bin, "openclaw"), 0o755); err != nil {
		t.Fatal(err)
	}
	c = &ctx{env: map[string]string{"HOME": h, "PATH": bin}, home: h, exe: testExe, goos: "linux", timeout: 10 * time.Second,
		pkgRoot: t.TempDir()} // a root without skills/okf, as for a lone binary
	return c, log
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// applyMCP plans MCP steps for every harness, applies them and returns the steps.
func applyMCP(t *testing.T, c *ctx, un bool) []*step {
	t.Helper()
	steps := mcpSteps(c, harnesses, un)
	execute(steps)
	return steps
}

func statuses(steps []*step) map[string]string {
	m := map[string]string{}
	for _, s := range steps {
		m[s.subject] = s.status
	}
	return m
}

func jsonAt(t *testing.T, path string, keys ...string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(read(t, path)), &v); err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		v = v.(map[string]any)[k]
	}
	return v
}

func compact(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func paths(c *ctx) (claude, omp, kimi, opencode, codex, hermes string) {
	return c.path(".claude.json"), c.path(".omp", "agent", "mcp.json"), c.path(".kimi-code", "mcp.json"),
		c.path(".config", "opencode", "opencode.json"), c.path(".codex", "config.toml"), c.path(".hermes", "config.yaml")
}

func TestEveryHarnessGetsTheBinaryEntryWithoutUvOrPackageRoot(t *testing.T) {
	c, log := home(t)
	steps := mcpSteps(c, harnesses, false)
	for subject, status := range statuses(steps) {
		if status == "blocked" && subject != "openclaw" { // the fake openclaw CLI is on PATH: nothing blocks
			t.Errorf("%s blocked: no uv and no package root must not block MCP", subject)
		}
	}
	execute(steps)
	for _, s := range steps {
		if s.status == "blocked" || s.status == "failed" {
			t.Fatalf("%s %s: %s", s.subject, s.status, s.detail)
		}
	}
	claude, omp, kimi, opencode, codex, hermes := paths(c)
	stdio := `{"args":["mcp"],"command":"` + testExe + `","env":{},"type":"stdio"}`
	for path, want := range map[string]string{claude: stdio, omp: stdio} {
		if got := compact(jsonAt(t, path, "mcpServers", "okf")); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
	if got := compact(jsonAt(t, kimi, "mcpServers", "okf")); got != `{"args":["mcp"],"command":"`+testExe+`"}` {
		t.Errorf("kimi: %s", got)
	}
	if got := compact(jsonAt(t, opencode, "mcp", "okf")); got != `{"command":["`+testExe+`","mcp"],"enabled":true,"type":"local"}` {
		t.Errorf("opencode: %s", got)
	}
	if toml := read(t, codex); !strings.Contains(toml, "command = \""+testExe+"\"\nargs = [\"mcp\"]") {
		t.Errorf("codex: %s", toml)
	}
	if yaml := read(t, hermes); !strings.Contains(yaml, "    command: \""+testExe+"\"\n    args: [\"mcp\"]") {
		t.Errorf("hermes: %s", yaml)
	}
	if got := read(t, log); !strings.HasPrefix(got, "mcp\nset\nokf\n") || !strings.Contains(got, `"command": "`+testExe+`"`) ||
		!strings.Contains(got, `"args": ["mcp"]`) {
		t.Errorf("openclaw: %q", got)
	}
}

func legacyHome(t *testing.T) (c *ctx, log string) {
	c, log = home(t)
	claude, omp, kimi, opencode, codex, hermes := paths(c)
	uv := `{"type":"stdio","command":"uv","args":` + legacyArgs + `,"env":{}}`
	write(t, claude, `{"mcpServers":{"okf":`+uv+`,"other":{"command":"x"}}}`)
	write(t, omp, `{"mcpServers":{"okf":`+uv+`}}`)
	write(t, kimi, `{"mcpServers":{"okf":{"command":"uv","args":`+legacyArgs+`}}}`)
	write(t, opencode, `{"mcp":{"okf":{"type":"local","command":["uv","run","--with","mcp<2","/old/okf/mcp/okf_mcp.py"],"enabled":true,"timeout":30000}}}`)
	write(t, codex, begin+"\n[mcp_servers.okf]\ncommand = \"uv\"\nargs = [\"run\", \"--with\", \"mcp<2\", \"/old/okf/mcp/okf_mcp.py\"]\nstartup_timeout_sec = 30\n"+end+"\n")
	write(t, hermes, begin+"\nmcp_servers:\n  okf:\n    command: \"uv\"\n    args: [\"run\", \"--with\", \"mcp<2\", \"/old/okf/mcp/okf_mcp.py\"]\n"+end+"\n")
	write(t, c.path(".openclaw", "openclaw.json"), `{mcp: {servers: {okf: {command: "uv", args: `+legacyArgs+`}}}}`)
	return c, log
}

func TestLegacyUvEntryIsAnUpdateAndApplyReplacesIt(t *testing.T) {
	c, log := legacyHome(t)
	for subject, status := range statuses(mcpSteps(c, harnesses, false)) {
		if status != "update" {
			t.Errorf("%s: %s, want update", subject, status)
		}
	}
	steps := applyMCP(t, c, false)
	for _, s := range steps {
		if !s.done {
			t.Errorf("%s %s: %s", s.subject, s.status, s.detail)
		}
	}
	claude, omp, kimi, opencode, codex, hermes := paths(c)
	for _, p := range []string{claude, omp, kimi, opencode, codex, hermes} {
		if text := read(t, p); strings.Contains(text, "okf_mcp.py") || strings.Contains(text, `"uv"`) {
			t.Errorf("%s still names uv or the script:\n%s", p, text)
		}
	}
	if got := compact(jsonAt(t, claude, "mcpServers", "other")); got != `{"command":"x"}` {
		t.Errorf("foreign server lost: %s", got)
	}
	if got := read(t, log); !strings.Contains(got, "unset\nokf\n") || !strings.Contains(got, "set\nokf\n") {
		t.Errorf("openclaw: %q", got)
	}
}

func TestUninstallRemovesBothForms(t *testing.T) {
	for name, setup := range map[string]func(*testing.T) (*ctx, string){
		"legacy uv entry": legacyHome,
		"binary entry": func(t *testing.T) (*ctx, string) {
			c, log := home(t)
			applyMCP(t, c, false)
			// the fake CLI registers nothing; a real one leaves the entry in openclaw.json
			write(t, c.path(".openclaw", "openclaw.json"), `{mcp: {servers: {okf: {command: "`+testExe+`", args: ["mcp"]}}}}`)
			return c, log
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, log := setup(t)
			os.Remove(log)
			steps := applyMCP(t, c, true)
			for _, s := range steps {
				if s.status == "blocked" || s.status == "failed" {
					t.Fatalf("%s %s: %s", s.subject, s.status, s.detail)
				}
			}
			claude, omp, kimi, opencode, codex, hermes := paths(c)
			for _, p := range []string{claude, omp, kimi, opencode} {
				if _, err := os.Stat(p); err == nil && strings.Contains(read(t, p), `"okf"`) {
					t.Errorf("%s still has okf:\n%s", p, read(t, p))
				}
			}
			for _, p := range []string{codex, hermes} {
				if _, err := os.Stat(p); err == nil && strings.Contains(read(t, p), "okf") {
					t.Errorf("%s still has okf:\n%s", p, read(t, p))
				}
			}
			if got := read(t, log); got != "mcp\nunset\nokf\n" {
				t.Errorf("openclaw: %q", got)
			}
		})
	}
}

func TestForeignOkfEntryIsNotReplaced(t *testing.T) {
	c, _ := home(t)
	claude, _, _, _, _, _ := paths(c)
	write(t, claude, `{"mcpServers":{"okf":{"command":"/usr/bin/other","args":["serve"]}}}`)
	if got := statuses(mcpSteps(c, []string{"claude"}, false))["claude"]; got != "blocked" {
		t.Errorf("foreign entry: %s, want blocked", got)
	}
}

func TestPackageRootNeedsOnlyTheSkillFile(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "skills", "okf", "SKILL.md"), "skill")
	if got := packageRoot(filepath.Join(root, "bin", "okf")); got != root {
		t.Errorf("root %s, want %s", got, root)
	}
}

// The okf entry of openclaw.json decides ownership, in JSON5 as written by hand: another server
// that names this executable, or an okf entry of someone else, never counts.
func TestOpenclawOwnershipReadsTheOkfEntryOnly(t *testing.T) {
	foreign := `{
  // my servers
  mcp: {servers: {
    'okf': {command: "/usr/bin/other", args: ["serve"],},
    mine: {command: "` + testExe + `", args: ["mcp"]},
  }},
}`
	for name, tc := range map[string]struct {
		body              string
		install, uninstal string
	}{
		"foreign okf entry":      {foreign, "blocked", "skip"},
		"our exe on another key": {`{mcp: {servers: {mine: {command: "` + testExe + `", args: ["mcp"]}}}}`, "create", "ok"},
		"own entry, json5":       {`{mcp: {servers: {/* ours */ okf: {command: '` + testExe + `', args: ['mcp']}}}}`, "ok", "remove"},
		"legacy entry":           {`{mcp: {servers: {okf: {command: "uv", args: ` + legacyArgs + `}}}}`, "update", "remove"},
		"no mcp section":         {`{other: 1}`, "create", "ok"},
		"duplicate okf keys":     {`{mcp: {servers: {okf: {command: "` + testExe + `", args: ["mcp"]}, okf: {command: "/usr/bin/other"}}}}`, "blocked", "blocked"},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := home(t)
			write(t, c.path(".openclaw", "openclaw.json"), tc.body)
			if got := mcpOpenclaw(c, false, []string{c.exe, "mcp"}).status; got != tc.install {
				t.Errorf("install: %s, want %s", got, tc.install)
			}
			if got := mcpOpenclaw(c, true, []string{c.exe, "mcp"}).status; got != tc.uninstal {
				t.Errorf("uninstall: %s, want %s", got, tc.uninstal)
			}
		})
	}
}

// A renamed binary (okf-lone) is okf's own when its entry equals what install writes.
func TestRenamedBinaryOwnsItsEntry(t *testing.T) {
	c, _ := home(t)
	c.exe = "/opt/lone/okf-lone"
	claude, _, _, _, _, hermes := paths(c)
	write(t, claude, `{"mcpServers":{"okf":{"type":"stdio","command":"/opt/lone/okf-lone","args":["mcp"],"env":{}}}}`)
	write(t, hermes, "mcp_servers:\n  okf:\n    command: \"/opt/lone/okf-lone\"\n    args: [\"mcp\"]\n")
	got := statuses(mcpSteps(c, []string{"claude", "hermes"}, false))
	if got["claude"] != "ok" || got["hermes"] == "blocked" {
		t.Errorf("statuses %v: a renamed binary's own entry must not block", got)
	}
}

// A config with credentials is never readable by others, not in the backup and not in the temporary
// file the new content passes through.
func TestConfigStaysPrivate(t *testing.T) {
	c, _ := home(t)
	claude, _, _, _, _, _ := paths(c)
	write(t, claude, `{"oauthAccount":"secret"}`)
	if err := os.Chmod(claude, 0o600); err != nil {
		t.Fatal(err)
	}
	steps := mcpSteps(c, []string{"claude"}, false)
	execute(steps)
	if !steps[0].done {
		t.Fatalf("%s: %s", steps[0].status, steps[0].detail)
	}
	for _, p := range []string{claude, claude + ".okf-cli.bak"} {
		if info, err := os.Stat(p); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v, want mode 0600", p, info, err)
		}
	}
	tmp := filepath.Join(t.TempDir(), "new")
	if err := writeNew(tmp, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(tmp); info.Mode().Perm() != 0o600 {
		t.Errorf("writeNew mode %v, want 0600", info.Mode().Perm())
	}
}
