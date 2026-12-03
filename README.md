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
brew install okf-cli
```

Release binaries and a source build: [Installation](https://rierek.github.io/okf-cli/overview/installation/). First steps, command reference and agent onboarding are on the same site.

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
rename (dry-run): 1 inbound, 0 outbound link(s), 0 wikilink(s) (0 skipped-ambiguous), 1 bundle(s), 0 sync source(s). Re-run with --apply.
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
