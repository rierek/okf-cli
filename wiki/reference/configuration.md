---
title: "Configuration: root resolution, .okf.toml and config.toml"
description: "How okf finds its catalogue, which keys .okf.toml and ~/.config/okf/config.toml read, and which environment variables matter (XDG config CLI)."
---

# okf configuration: `.okf.toml` and `config.toml`

okf has two optional config files and a short list of environment variables. Both files are TOML. For terms such as *root* and *bundle* see the [Glossary](/okf-cli/reference/glossary/).

## Root resolution order

Every command needs a catalogue root. okf picks it in this order and stops at the first hit:

```mermaid
flowchart TD
    A[okf command] --> G{--global?}
    G -- yes --> U[root from ~/.config/okf/config.toml]
    G -- no --> R{--root PATH?}
    R -- yes --> P[PATH, made absolute]
    R -- no --> W[walk up from cwd: marker in the directory or its docs/ child]
    W -- found --> F[that directory]
    W -- nothing --> B[nearest directory above cwd whose root index.md declares okf_version]
    B -- found --> F
    B -- nothing --> U
    U -- not set --> E[exit 3: no catalogue or declared OKF bundle found]
```

1. `--global`: use `root` from the user config, whatever lies above the working directory. `--global` together with `--root` is an error (exit 2: `--global and --root exclude each other`). Without a configured `root` the exit code is 3.
2. `--root PATH`: a leading `~` is expanded and the path is made absolute. A directory that does not exist is exit 3 (`root not found`).
3. The nearest catalogue above the working directory. In each directory okf tests the directory itself and its `docs/` child for a marker. A marker is `.okf.toml`, or `SPEC.md` together with `TYPES.md`. The `docs/` child lets you run okf from a repository whose catalogue lives in `<workspace>/docs`. A marker wins at any height.
4. The nearest bundle above the working directory: a directory whose root `index.md` declares `okf_version`. A bundle without it needs `--root`.
5. `root` in the user config.

When nothing is found, okf exits 3:

```text
$ (no user config, cwd=/tmp) okf list ...

[stderr]
ERROR: no catalogue or declared OKF bundle found in cwd or its ancestors and no root in /tmp/okf-facts/home/.config/okf/config.toml; pass --root <path>
[exit 3]
```

:::note
`--root` and `--global` are options of `okf` itself. Put them before the command: `okf --root /path find git`.
:::

## Config files

**`<root>/.okf.toml`**
- Scope: one catalogue
- Keys: `bundle`, `types_source`, `ignore_rules`, `registry_format`, `wikilink_checked_bundles`, `external`, `[published]`, `[register]` (`scope`, `file`, `include`, `copies`)

**`~/.config/okf/config.toml`**
- Scope: the user
- Keys: `root`, `[tui]`

### `.okf.toml`

**`bundle`** (string)
- Effect: names the one real bundle among scaffolding directories. Narrows index and search to it.

**`types_source`** (path)
- Effect: location of `TYPES.md`. `okf check --types` overrides it.

**`ignore_rules`** (list)
- Effect: rule ids that `check` skips. An entry ending in `*` is a prefix.

**`registry_format`** (`"table"` or `"block"`)
- Effect: form that `okf tags --register` writes. Any other value is exit 2: `registry_format must be "table" or "block"`.

**`wikilink_checked_bundles`** (list)
- Effect: bundles in which wikilinks are checked.

**`external`** (list)
- Effect: bundles of the catalogue that belong to another repository. A name is the directory name, or `_archive/<name>` for an archived bundle. `okf` reads these bundles and never writes into them.

**`[published]`** (table)
- Effect: bundle name to the source path it is copied from. Such a copy is read-only like an external bundle. This is the write guard only; the glossary registers a catalogue holds as copies are declared in `[register.copies]` (see [`okf glossary`](/okf-cli/reference/commands/glossary/)).

**`[register]`** (table)
- Effect: the glossary registers. `scope` and `file` declare the register of the root, `include` lists the scopes of other registers it reads, and `copies` (scope to path, relative to the root) declares the published copies a catalogue holds. The top-level `[published]` table is not read for copies; an entry in it that ends in `.jsonl` gets a note from the glossary commands.

Example:

```toml title=".okf.toml"
registry_format = "table"
wikilink_checked_bundles = ["handbook"]
external = ["vendor-docs"]
ignore_rules = ["kc/asset/entry-file-description"]
```

### `~/.config/okf/config.toml`

The key `root` is an absolute path or a path that starts with `~/`. The table `[tui]` holds the settings of [`okf tui`](/okf-cli/reference/commands/tui/). The table `[embedding]` holds the embedding service of the semantic arm.

```toml title="~/.config/okf/config.toml"
root = "~/knowledge"
```

A relative value is exit 2:

```text
ERROR: /tmp/okf-facts/home/.config/okf/config.toml: root must be an absolute path or start with ~/
[exit 2]
```

With this file set, a command run from any directory finds the catalogue (step 4 above), and `--global` forces it even inside another catalogue.

#### `[embedding]`

The semantic arm of `okf find`, `okf build-semantic-index`, the coverage in `okf prime` and the semantic refresh of `okf tui` send one OpenAI-compatible `/v1/embeddings` request: `{"model": <model>, "input": [...]}`, answered with `data[].embedding`.

```toml title="~/.config/okf/config.toml"
[embedding]
endpoint = "http://localhost:11434/v1/embeddings"
model = "bge-m3"
# key_env = "MY_EMBEDDING_KEY"
```

| Key | Default | Meaning |
|---|---|---|
| `endpoint` | `https://api.voyageai.com/v1/embeddings` | An http or https URL. |
| `model` | `voyage-3-large` | The model to ask for. Must not be empty. Vectors of another model stay in the store and are not read. |
| `key_env` | `VOYAGE_API_KEY` | The name of the environment variable that holds the key. okf sends it as `Authorization: Bearer <value>`. Without `key_env` no header is sent. |

Without an `[embedding]` table all three defaults apply, so an existing Voyage setup keeps working. With a table, set `endpoint` and `model`; `key_env` is then empty unless you name it.

For a local Ollama or LM Studio setup, the commands and what leaves your machine, see [Local embeddings](/okf-cli/features/local-embeddings/).

A key value never belongs in a file. Another key in the table, such as `api_key`, is exit 2 and the message names the key and says to name an environment variable in `key_env`. An `endpoint` that is not an http or https URL, an `endpoint` with a user name or password in it, an empty `model` and a value that is not a string are exit 2. With a `key_env`, a plain `http` endpoint is exit 2 unless the host is `localhost`, an address of `127.0.0.0/8` or `::1`: a key is sent over `https` only, or to your own machine. If the variable named in `key_env` is unset or empty, `okf build-semantic-index` writes nothing and notes `semantic index build skipped (<VAR> not set)`, and `okf find` returns lexical results with one note.

## Environment variables

| Variable | Read by | Effect |
|---|---|---|
| `XDG_CONFIG_HOME` | okf | Moves the user config to `$XDG_CONFIG_HOME/okf/config.toml`. A relative value is ignored. Default: `~/.config`. |
| `VOYAGE_API_KEY` | `okf build-semantic-index`, `okf find`, `okf tui` | The default `key_env` of `[embedding]`: the key for the Voyage embeddings. Without it `okf build-semantic-index` exits 0 and writes nothing. A CI job cannot detect a missing key from the exit code. |
| `COLUMNS` | `okf --help` and command help | Width for wrapping help text, when it is a positive integer. |
| `OKF_BIN` | the MCP server | Path of the `okf` binary the server runs. Any non-empty value is used as is. Otherwise the server tries `<package>/bin/okf`, then `<package>/go/bin/okf`, then `okf` on `PATH`. |
| `OKF_MCP_MAX_CHARS` | the MCP server | Output ceiling, default `120000`. A longer result is an error that asks the caller to narrow the call. |

One embedding endpoint serves concepts and tags: the semantic arm, `okf build-semantic-index`, `okf tags --register` and `okf build-tagvec` all read `[embedding]`. Stored vectors keep the model that made them; a model change embeds again.

## Files okf writes

| Path | Written by | Content |
|---|---|---|
| `<root>/.fts/fts.sqlite` | `okf build-index` | Lexical search index (SQLite FTS5). Git shows it as untracked unless you ignore it. |
| `<root>/.tagvec/tag_vectors.sqlite` | `okf build-semantic-index`, `okf tags --register` | Tag and concept vectors for the semantic arm. |
| `<root>/_ctx/*.md` | `okf ctx create` and the other ctx verbs | One ctx bundle per file. |
| `index.md`, `index-map.md` in a bundle | `okf reindex` | Listing between `<!-- okf:index -->` markers. Text outside the markers is kept. |

`okf install` is a dry run until you pass `--apply`. With `--apply` it writes under `$HOME`:

- the agent skill: `~/.claude/skills/okf` (Claude), `~/.agents/skills/okf` (Codex and omp), `~/.hermes/skills/okf`, `~/.openclaw/skills/okf`;
- an MCP registration for each detected agent (for Claude through `claude mcp add`, for omp in `~/.omp/agent/mcp.json`);
- shell completion: `~/.zsh/completions/_okf` plus a managed block in `.zshrc`; for bash `${XDG_DATA_HOME:-~/.local/share}/bash-completion/completions/okf`; for fish `$XDG_CONFIG_HOME/fish/completions/okf.fish`;
- a wrapper `~/.local/bin/okf`, only for a source checkout when `okf` is not on `PATH`.

`okf install --uninstall --apply` removes what install created. See [`okf install`](/okf-cli/reference/commands/okf-install/).
