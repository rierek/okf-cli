// Package mcpserver serves the mechanical okf verbs as MCP tools over stdio (`okf mcp`). Each tool
// starts the okf executable itself with --json and returns the one envelope it prints, reduced to
// {data, warnings} (plus next when the command names a next step, and error when the command failed with a result). All correctness logic lives
// in the commands; this package only marshals parameters to argv and the envelope back.
//
// The tool table below is the one place that names a tool, its command and its parameters; the
// description of each tool is the text file descriptions/<tool>.txt.
package mcpserver

import (
	"embed"
	"strconv"
)

//go:embed descriptions/*.txt
var descriptions embed.FS

type kind int

const (
	text   kind = iota // string, default ""
	flag               // boolean, default false
	count              // integer with a default
	maybeN             // integer or null, default null
)

// param is one tool parameter besides `root` and `use_global`, which every tool carries.
// Option "" makes a text param a positional of the command, in table order; a text param with an
// Option is emitted as `<Option> <value>` when non-empty, a count or maybeN param when set (0
// counts as set), a flag when true. Value options come before boolean options in argv.
type param struct {
	Name     string
	Kind     kind
	Required bool
	Default  int // count only
	Option   string
}

// tool maps one MCP tool to a command. Verb is a fixed leading positional (ctx list, ctx show);
// Flags are fixed boolean options (prime asks for the compact form). Writes marks a command that
// changes files: its child runs to its end even when the client cancels the call, never killed
// half way through a write.
type tool struct {
	Name, Command, Verb string
	Writes              bool
	Flags               []string
	Params              []param
}

func pos(name string) param       { return param{Name: name, Required: true} }
func optPos(name string) param    { return param{Name: name} }
func opt(name, o string) param    { return param{Name: name, Option: o} }
func toggle(name, o string) param { return param{Name: name, Kind: flag, Option: o} }
func num(name, o string, d int) param {
	return param{Name: name, Kind: count, Option: o, Default: d}
}
func optNum(name, o string) param { return param{Name: name, Kind: maybeN, Option: o} }

var tools = []tool{
	{Name: "okf_find", Command: "find", Params: []param{pos("query"), opt("where", "--where"), num("limit", "--limit", 10)}},
	{Name: "okf_read", Command: "read", Params: []param{pos("path"), opt("section", "--section"),
		toggle("frontmatter_only", "--frontmatter-only"), toggle("body_only", "--body-only"),
		optNum("follow", "--follow"), toggle("inbound", "--inbound"), optNum("max_tokens", "--max-tokens")}},
	{Name: "okf_toc", Command: "toc", Params: []param{pos("path")}},
	{Name: "okf_index", Command: "index", Params: []param{optPos("bundle"), toggle("full", "--full")}},
	{Name: "okf_list", Command: "list", Params: []param{opt("where", "--where")}},
	{Name: "okf_check", Command: "check", Params: []param{optPos("target")}},
	{Name: "okf_reindex", Command: "reindex", Writes: true, Params: []param{pos("target")}},
	{Name: "okf_refs", Command: "refs", Params: []param{pos("path"), opt("scan_root", "--scan-root")}},
	{Name: "okf_rename", Command: "rename", Writes: true, Params: []param{pos("old"), pos("new"),
		toggle("apply", "--apply"), toggle("force", "--force")}},
	{Name: "okf_ctx_list", Command: "ctx", Verb: "list", Params: []param{opt("for_path", "--for")}},
	{Name: "okf_ctx_show", Command: "ctx", Verb: "show", Params: []param{pos("slug")}},
	{Name: "okf_wikilinks", Command: "wikilinks", Params: []param{optPos("target"), toggle("unresolved", "--unresolved")}},
	{Name: "okf_tags", Command: "tags", Params: []param{optPos("query"), num("limit", "--limit", 8)}},
	{Name: "okf_build_index", Command: "build-index"},
	{Name: "okf_build_semantic_index", Command: "build-semantic-index"},
	{Name: "okf_prime", Command: "prime", Flags: []string{"--compact"}},
	{Name: "okf_info", Command: "info"},
	{Name: "okf_sync_export", Command: "sync-export", Params: []param{pos("concept"), pos("block_id")}},
	{Name: "okf_sync_insert", Command: "sync-insert", Writes: true, Params: []param{pos("consumer"), pos("concept"), pos("block_id"),
		toggle("apply", "--apply")}},
	{Name: "okf_sync_status", Command: "sync-status", Params: []param{optPos("target"), opt("source", "--source"),
		opt("block", "--block")}},
	{Name: "okf_sync_update", Command: "sync-update", Writes: true, Params: []param{optPos("target"), opt("source", "--source"),
		opt("block", "--block"), toggle("apply", "--apply"), toggle("force", "--force")}},
}

const (
	rootDoc = "Catalogue root; omit to detect the catalogue or declared bundle (root index.md with okf_version) " +
		"of the server's working directory, then the root of the user config " +
		"(a leading ~ is expanded). Fails with invalid_input together with use_global."
	globalDoc = "Use the root of the user config (the central Knowledge-Catalogue) even when a project " +
		"catalogue lies above the working directory."
)

// schema is the JSON input schema of the tool: `root` and `use_global` plus its own params.
func (t tool) schema() map[string]any {
	props := map[string]any{
		"root":       map[string]any{"type": "string", "default": "", "description": rootDoc},
		"use_global": map[string]any{"type": "boolean", "default": false, "description": globalDoc},
	}
	required := []string{}
	for _, p := range t.Params {
		var s map[string]any
		switch p.Kind {
		case text:
			s = map[string]any{"type": "string", "default": ""}
		case flag:
			s = map[string]any{"type": "boolean", "default": false}
		case count:
			s = map[string]any{"type": "integer", "default": p.Default}
		case maybeN:
			s = map[string]any{"anyOf": []any{map[string]any{"type": "integer"}, map[string]any{"type": "null"}}, "default": nil}
		}
		if p.Required {
			delete(s, "default")
			required = append(required, p.Name)
		}
		props[p.Name] = s
	}
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// argv is the command line of one call: `[--root=<r>] [--global] <command> [<verb>] <value options>
// <boolean options> <fixed flags> --json [-- <positionals>]`. Value options use the `--opt=value`
// form and positionals follow `--`, so a value that starts with `-` stays a value and never
// becomes an option. args holds the decoded tool arguments, with the defaults of the schema applied.
func (t tool) argv(args map[string]any) []string {
	var argv []string
	if root, _ := args["root"].(string); root != "" {
		argv = append(argv, "--root="+root)
	}
	if g, _ := args["use_global"].(bool); g {
		argv = append(argv, "--global")
	}
	argv = append(argv, t.Command)
	if t.Verb != "" {
		argv = append(argv, t.Verb)
	}
	for _, p := range t.Params {
		switch s, _ := args[p.Name].(string); {
		case p.Kind == text && p.Option != "" && s != "":
			argv = append(argv, p.Option+"="+s)
		case p.Kind == count: // the SDK has applied the default of the schema
			n, _ := integer(args[p.Name])
			argv = append(argv, p.Option+"="+strconv.Itoa(n))
		case p.Kind == maybeN:
			if n, ok := integer(args[p.Name]); ok {
				argv = append(argv, p.Option+"="+strconv.Itoa(n))
			}
		}
	}
	for _, p := range t.Params {
		if b, _ := args[p.Name].(bool); p.Kind == flag && b {
			argv = append(argv, p.Option)
		}
	}
	argv = append(append(argv, t.Flags...), "--json")
	var positionals []string
	for _, p := range t.Params {
		if s, _ := args[p.Name].(string); p.Kind == text && p.Option == "" && s != "" {
			positionals = append(positionals, s)
		}
	}
	if positionals != nil {
		argv = append(append(argv, "--"), positionals...)
	}
	return argv
}

// integer reads a JSON number argument as an int; false for an absent or null value. The SDK
// decodes every JSON number as float64.
func integer(v any) (int, bool) {
	n, ok := v.(float64)
	return int(n), ok
}
