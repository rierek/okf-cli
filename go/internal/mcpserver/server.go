package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rierek/okf-cli/go/internal/cli"
)

// defaultMaxChars is the ceiling on one result (OKF_MCP_MAX_CHARS overrides it). Beyond it the
// consumer drops the call entirely, so returning the payload helps nobody; an error naming the
// remedy does. Sized so the largest legitimate bundle listing passes and a catalogue-wide dump
// does not.
const defaultMaxChars = 120000

// Register attaches the `mcp` command: the server over stdio, started by an MCP client.
func Register(app *cli.App) {
	app.Attach("mcp", cli.Spec{Handler: func(string, *cli.Args) (any, error) {
		bin, err := os.Executable()
		if err != nil {
			return nil, err
		}
		return nil, Serve(context.Background(), bin)
	}})
}

// Serve answers MCP requests on stdin and stdout until the client closes the connection; the
// requests read before the end of the input are answered first. Every tool call starts bin.
func Serve(ctx context.Context, bin string) error {
	return serve(ctx, bin, &mcp.StdioTransport{})
}

func serve(ctx context.Context, bin string, t mcp.Transport) error {
	max, err := maxChars()
	if err != nil {
		return err
	}
	return New(bin, max).Run(ctx, replyFirst{t})
}

func maxChars() (int, error) {
	v, ok := os.LookupEnv("OKF_MCP_MAX_CHARS")
	if !ok {
		return defaultMaxChars, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("OKF_MCP_MAX_CHARS is not an integer: %q", v)
	}
	return n, nil
}

// New builds the server with the 21 tools; each call starts bin and rejects an answer of more than
// maxChars characters.
func New(bin string, maxChars int) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "okf", Version: cli.Version}, nil)
	for _, t := range tools {
		desc, err := descriptions.ReadFile("descriptions/" + t.Name + ".txt")
		if err != nil {
			panic(err)
		}
		mcp.AddTool(s, &mcp.Tool{Name: t.Name, Description: strings.TrimSpace(string(desc)), InputSchema: t.schema()},
			func(ctx context.Context, _ *mcp.CallToolRequest, args map[string]any) (*mcp.CallToolResult, map[string]any, error) {
				out, err := run(ctx, bin, maxChars, t, args)
				return nil, out, err
			})
	}
	return s
}

// run starts bin for one call and reads its one envelope {command, ok, data, warnings, next, error}.
// Success and failure come from the envelope alone, never from the exit code: `ok` true returns
// {data, warnings}; `ok` false with a result (check findings, drift rows, ambiguous-section
// candidates) returns {data, warnings, error}; both add `next` when the envelope carries a next step; `ok` false without a result, or stdout that is not
// one envelope, is an error. Nothing is read from stderr except to explain a stdout that is no
// envelope.
func run(ctx context.Context, bin string, maxChars int, t tool, args map[string]any) (map[string]any, error) {
	if t.Writes {
		ctx = context.WithoutCancel(ctx) // a started write is never killed half way
	}
	cmd := exec.CommandContext(ctx, bin, t.argv(args)...)
	// A UTF-8 character takes at most 4 bytes: a capture of 4*maxChars+1 bytes holds more than
	// maxChars characters exactly when the output is over the budget.
	stdout, stderr := &capped{max: 4*maxChars + 1}, &capped{max: 4*maxChars + 1}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if _, exited := err.(*exec.ExitError); !exited {
			return nil, fmt.Errorf("okf %s could not run: %v", t.Command, err)
		}
	}
	if n := utf8.RuneCount(stdout.buf.Bytes()); n > maxChars {
		size := fmt.Sprint(n)
		if stdout.cut { // the capture ends at the cap: the true size is unknown
			size = "more than " + fmt.Sprint(maxChars)
		}
		return nil, fmt.Errorf("okf %s produced %s characters, over the %d character budget. "+
			"Narrow the call -- pass a bundle, filter with where (for example "+
			"where=\"type = Runbook\"), or use find for a ranked subset.", t.Command, size, maxChars)
	}
	var env struct {
		OK       *bool           `json:"ok"`
		Data     json.RawMessage `json:"data"`
		Warnings json.RawMessage `json:"warnings"`
		Next     json.RawMessage `json:"next"`
		Error    json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(stdout.buf.Bytes(), &env); err != nil || env.OK == nil || env.Data == nil ||
		env.Warnings == nil || env.Error == nil {
		return nil, fmt.Errorf("okf %s did not print one JSON envelope (exit %d): %s",
			t.Command, cmd.ProcessState.ExitCode(), clip(strings.TrimSpace(stderr.buf.String()), maxStderrChars))
	}
	result := map[string]any{"data": env.Data, "warnings": env.Warnings}
	if env.Next != nil && string(env.Next) != "null" {
		result["next"] = env.Next
	}
	if *env.OK {
		return result, nil
	}
	if string(env.Data) == "null" {
		var e struct{ Kind, Message string }
		_ = json.Unmarshal(env.Error, &e)
		return nil, fmt.Errorf("okf %s failed: %s: %s", t.Command, e.Kind, e.Message)
	}
	result["error"] = env.Error
	return result, nil
}

// capped keeps the first max bytes written to it and drops the rest, so a child that prints
// without end never grows the server; Write still succeeds, which keeps the child from blocking.
type capped struct {
	buf bytes.Buffer
	max int
	cut bool
}

func (c *capped) Write(p []byte) (int, error) {
	n := len(p)
	if room := max(c.max-c.buf.Len(), 0); len(p) > room {
		c.cut = true
		p = p[:room]
	}
	c.buf.Write(p)
	return n, nil
}

// maxStderrChars bounds the stderr text that an error message carries.
const maxStderrChars = 1000

// clip shortens s to n characters, marking the cut.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
