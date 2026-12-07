# okf-cli — CLI and MCP server for Open Knowledge Format (OKF) 0.3 catalogues

Search, navigate, validate and refactor a **catalogue of [Open Knowledge Format (OKF) 0.3](https://github.com/open-knowledge-format/open-knowledge-format) bundles** — markdown files with YAML frontmatter, built for humans and AI agents. okf-cli is the catalogue layer on top of conformant bundles (it checks them like the reference validator and adds catalogue functions such as cross-bundle links, ctx bundles and canon blocks) and a **persistent context layer, not a memory layer**: [what that means](https://rierek.github.io/okf-cli/about/context-layer/), [how it conforms](https://rierek.github.io/okf-cli/reference/conformance/).

**Documentation:** <https://rierek.github.io/okf-cli/> — install, first steps, features, command reference and agent onboarding.

- **Agent-ready.** `read` returns one section, or a page together with the pages it links to, in one call; one command registers an MCP server and an agent skill with Claude Code, Codex, opencode, omp, Kimi Code, OpenClaw and Hermes; `prime` onboards a fresh agent session in one call.
- **Predictable.** Every command answers `--json` with one envelope, and every failure has an exit code that names its class.
- **Hybrid search.** Local SQLite FTS5/BM25 plus optional semantic arm (embeddings from a configurable OpenAI-compatible endpoint, default Voyage), narrowed by one `--where` filter language.
- **Safe refactoring.** `rename` and `archive` move a concept and rewrite every inbound and outbound link. Every mutating command previews a unified diff before `--apply` writes it.
- **Trust and freshness.** OKF 0.3 provenance (`generated`, `sources`, `verified`, `stale_after`) is checked by `check`, recorded by `verify` and queried by `--where`.
- **Catalogue-aware.** Works across many bundles at once, not only one.

Keywords: Open Knowledge Format, OKF 0.3, persistent context layer, knowledge base CLI, markdown frontmatter, MCP server, Claude Code, agent memory, Obsidian, BM25, link checker, wikilinks.

## Install

```bash
brew install rierek/tap/okf-cli   # installs okf and the same binary as okf-cli
okf --version                     # okf-cli 0.3.0 (OKF spec 0.3)
okf install --apply               # MCP server and skill for Claude Code, Codex, opencode, omp, Kimi Code, OpenClaw, Hermes
```

Other channels:

- `go install github.com/rierek/okf-cli/go/cmd/okf@latest` (Go 1.26 or newer, without the agent skill).
- Release binaries for macOS and Linux (`amd64`, `arm64`) and Windows (`amd64`, `okf-windows-amd64.exe`; rename it to `okf.exe`; `okf install` is not tested on Windows) with `SHA256SUMS` and provenance. Check: `shasum -a 256 -c --ignore-missing SHA256SUMS`.

See [Installation](https://rierek.github.io/okf-cli/overview/installation/).

The binary is called `okf`. Other OKF tools install a binary of the same name (for example W4G1/okf and OKF Agent Memory); keep one of them on your `PATH`. The Homebrew formula declares `conflicts_with` for OKF Agent Memory. Homebrew also links `okf-cli`, the same binary under a name no other OKF tool uses.

## Quick start

okf-cli works on a catalogue of bundles and on a single bundle. For a single bundle, such as `bundles/acme_retail` of the [spec repository](https://github.com/open-knowledge-format/open-knowledge-format), pass the bundle directory with `--root` before the command:

```bash
okf --root bundles/acme_retail check --strict   # OK — 0 violations
okf --root bundles/acme_retail build-index      # local BM25 index
okf --root bundles/acme_retail find margin      # ranked results
okf --root bundles/acme_retail prime            # onboarding text for an agent session
okf mcp                                         # MCP server on stdio
```

Without `--root`, okf looks upwards from the working directory for a catalogue marker (`.okf.toml`, or `SPEC.md` with `TYPES.md`, also in a `docs/` child). Without a marker, a bundle whose root index.md declares `okf_version` is used. Then okf falls back to the `root` in `~/.config/okf/config.toml`. A bundle without `okf_version` needs `--root`. Where nothing is found, the command exits with code 3 and asks for `--root`.

Link and path forms follow the 0.3 rules: a `/x` path is relative to the bundle root, and `okf migrate` upgrades a 0.2 bundle.

Versioning: major and minor of okf-cli follow the OKF spec version (spec 0.3, so okf-cli 0.3.x). Only the patch number counts CLI releases.

## Demo

Ranked search over a catalogue:

![okf find: ranked results with title, type, path and snippet](assets/find.png)

Link-safe rename (dry-run) shows one unified diff per rewritten file, then the plan:

```
$ okf rename notes/ref.md notes/reference.md
--- a/_ctx/demo.md
+++ b/_ctx/demo.md
@@ -10,4 +10,4 @@
 | 1 | pflicht | [notes (draft)](/b/notes (draft).md) |  |
 | 2 | pflicht | [intro](/intro.md) |  |
 | 3 | pflicht | [design](/notes/design.md) |  |
-| - | nachschlag | [ref](/notes/ref.md) | nur bei Bedarf |
+| - | nachschlag | [reference](/notes/reference.md) | nur bei Bedarf |
rename from notes/ref.md
rename to notes/reference.md
would move   notes/ref.md  ->  notes/reference.md
  inbound    _ctx/demo.md   /notes/ref.md  ->  /notes/reference.md
  ctx        demo (reference)
  reindex    notes
rename: would move 1 concept, rewrite 1 inbound link, 0 outbound links, 0 path fields, 0 wikilinks (0 skipped-ambiguous), 0 sync sources, reindex 1 bundle
Next: okf rename notes/ref.md notes/reference.md --apply
```

## How it differs

| | okf | single-bundle tools |
|---|---|---|
| scope | catalogue of many bundles | one bundle |
| dependencies | one static binary, no runtime | varies |
| link-safe move/rename | yes | rarely |
| search | BM25 + semantic, local index | varies |

Catalogue-aware fork inspired by Cole Medin's single-bundle OKF CLI. Related OKF projects: [open-knowledge-format](https://github.com/open-knowledge-format/open-knowledge-format) (spec), [openknowledge-sh/openknowledge](https://github.com/openknowledge-sh/openknowledge), [okf-enforcer](https://github.com/MartinForReal/okf-enforcer) (Obsidian).

The Go binary replaced the Python CLI in 0.2.5; the [0.2.5 release page](https://rierek.github.io/okf-cli/releases/v0-2-5/) lists what differs.

## Verification against the reference validator

On 2026-12-03, `validate.py --strict` of the spec repository (`skills/okf-generate/scripts/validate.py`) and `okf check --strict` both report no finding on the four example bundles of the spec repository: `acme_retail`, `crypto_bitcoin`, `ga4` and `stackoverflow`.

```bash
git clone https://github.com/open-knowledge-format/open-knowledge-format
python3 open-knowledge-format/skills/okf-generate/scripts/validate.py open-knowledge-format/bundles/acme_retail --strict
okf --root open-knowledge-format/bundles/acme_retail check --strict
```

Each rule names its spec section; `okf rule <rule-id>` prints it with the `validate.py` code. The Go tests replay recorded `validate.py` results (`go/internal/check/testdata/parity`); they do not run Python. [How okf conforms](https://rierek.github.io/okf-cli/reference/conformance/).

## Limitations

- **Undeclared bundles need `--root`.** okf finds a catalogue (marker) or a bundle whose root `index.md` declares `okf_version` above the working directory; a 0.2 or undeclared bundle needs `--root` (then `okf migrate`).
- **Cross-bundle links.** A link `../<bundle>/x.md` is an edge of the catalogue. The spec (§6) treats it as external, so a foreign consumer ignores it.
- **Semantic search needs an embedding endpoint.** A local Ollama or LM Studio server works without a key and keeps text on the machine ([Local embeddings](https://rierek.github.io/okf-cli/features/local-embeddings/)); the default is Voyage with `VOYAGE_API_KEY`. Without the key, or with an unreachable endpoint, `build-semantic-index` exits 0 and writes nothing. BM25 search is local.
- **Not a memory layer, no cloud sources.** okf-cli stores curated context in files. It has no connector for BigQuery or Knowledge Catalog.
- **Catalogue rules beyond the spec.** On a single bundle `okf check` runs only the `okf/*` rules; nearly all map to a `validate.py` code (`okf rule` lists them). In a catalogue the `kc/*` rules (type and tag registration, link and asset checks, ctx, sync, canon blocks) run too, except on external bundles; each finding names its `profile` (`OKF` or `local`), and `--ignore 'kc/*'` leaves the spec rules.
- **Platforms.** macOS and Linux (`amd64`, `arm64`) via Homebrew or release binary; Windows (`amd64`) as release binary, `okf install` untested there. Binaries are not signed or notarised.
- **Binary name.** `okf` is also the binary name of other OKF tools (for example W4G1/okf and OKF Agent Memory); Homebrew links `okf-cli` as an unambiguous name.

Open defects with workarounds: [Known limitations](wiki/known-limitations.md).

## Learn more

- [Google Cloud blog: How the Open Knowledge Format can improve data sharing](https://cloud.google.com/blog/products/data-analytics/how-the-open-knowledge-format-can-improve-data-sharing) — the original announcement
- [OKF 0.3 specification](https://github.com/open-knowledge-format/open-knowledge-format/blob/main/SPEC.md) and [reference repository](https://github.com/open-knowledge-format/open-knowledge-format)
- [okf.md](https://okf.md/) — community guide: [spec walkthrough](https://okf.md/spec/), [FAQ](https://okf.md/faq/), [tools](https://okf.md/tools/), [ecosystem map](https://okf.md/ecosystem-map/)
- [Karpathy's LLM Wiki gist](https://gist.github.com/karpathy/442a6bf555914893e9891c11519de94f) — the idea that inspired much of the ecosystem

## Development

```bash
just test     # the Go tests of the module (`go test ./...`)
just go-find-smoke      # `okf find` with a PATH that holds no python3 and no uv
just brew-local-check   # renders the formula from packaging/homebrew/okf-cli.rb.tmpl, installs the prebuilt host binary in a throwaway local tap and runs `brew test`
just check    # conformance scan against a real catalogue
just prime
just setup    # the okf install plan; add --apply to perform it
```

`just test` must be green before anything in `go/` or in the fixture catalogue `tests/catalogue/` is committed. Tests never write into a real catalogue. `just check` and `just prime` take a catalogue root as argument; their default is a personal catalogue path set at the top of the `justfile`.

The fixture catalogue for tests and smoke runs is `tests/catalogue/`.

The Go module is `go/` (own `go.mod`, pure Go, no cgo; dependencies in `go/go.mod`). `go/cmd/okf/main.go` is the entry point and the one place that wires the commands together. The shared core lives in `go/internal/` (`okferr` exit codes, `envelope` the `--json` envelope, `catalogue`, `frontmatter`, `where` the `--where` grammar, `spec`, `linkscan`, `history`, `sqlstore`, `tagvec`, `stdio`, `complete` shell completion, `cli` the command table). Each command area owns one package there with one `Register` function, for example `find`, `check`, `ctx`, `move` (rename, archive), `indexwrite` (reindex), `tagwrite`, `wikisync`, `install` and `buildtagvec`. `yamlpatch` is the one writer of frontmatter: it patches the lines of the edited value and keeps everything else byte for byte. Run the Go unit tests with `go test ./...` in `go/`; the black-box proof is `just golden-go`. `okf install` writes the completion scripts embedded in the binary (`go/internal/complete/okf.{zsh,bash,fish}`); `just go-completion-scripts` regenerates them from the Python completion glue.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Spec changes go upstream to [open-knowledge-format](https://github.com/open-knowledge-format/open-knowledge-format).

## License

[Apache-2.0](LICENSE)
