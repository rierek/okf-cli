# okf-cli 0.3.0 — OKF spec 0.3 and okf migrate

Release 0.3.0 implements OKF spec 0.3. Release page: <https://rierek.github.io/okf-cli/releases/v0-3-0/>.

Versioning: major and minor of okf-cli follow the OKF spec version (spec 0.3, so okf-cli 0.3.x). Only the patch number counts CLI releases. The last published release is 0.2.6; 0.2.7 was never published, so this page and the upgrade notes compare against 0.2.6.

## Why

OKF spec 0.3 appeared on 2026-11-18. It changes how bundles link, who is named as author, and what counts as a concept. okf-cli 0.3.0 reads, checks and writes spec 0.3 and gives the same verdict as the reference validator. It also brings the first migration tool: `okf migrate` moves 0.2 bundles, hull sources and whole catalogues to 0.3 without lowering a trust tier.

## What changes for you

- **Link form (spec section 6).** A link or path field that starts with `/` is rooted at the bundle. A path without `/` starts at the directory of the file. Links between bundles are relative (`../<bundle>/<path>.md`). The catalogue-wide form `/<bundle>/<path>.md` is gone. `rename`, `reindex` and the tag verbs write only the new forms.
- **`generated` replaces `timestamp`.** A concept names its author in `generated: {by, at}`. `okf migrate` converts `timestamp` and never guesses the actor: you pass it with `--actor`.
- **The honesty rule.** An agent that changes the content of a file sets `generated` to its own actor and the current time. The trust tier then drops until a person confirms the file again. Typo fixes, renames, reindex and tag changes leave `generated` alone. `okf migrate` never lowers a tier.
- **Migration path.** Commit the catalogue, run `okf migrate` as a dry run, read the plan, run it again with `--apply`, commit, then run `okf check` and a second `okf migrate`. The second run plans 0 changes. A hull source migrates with `--mount`. The guide is [Migrate to OKF 0.3](https://rierek.github.io/okf-cli/use-cases/migrate-to-okf-0-3/).
- **`fix-crosslinks` is removed**, together with the rule `kc/link/crosslink-format`. `okf migrate --step links` rewrites old links; `kc/link/legacy-link` reports what is left.
- **`okf --version`** prints `okf-cli 0.3.0 (OKF spec 0.3)`, and `okf prime` opens with the same line. The MCP server reports `0.3.0` as its version.
- **One Go binary.** The Python CLI is retired. Homebrew, skills, hooks and the MCP server (`okf mcp`) run the Go binary.
- **Glossary register.** `okf glossary` looks up the terms of a project by name, alias, handle or ID (for example `show`, `list`, `export`, `validate`) and changes them with plan and `--dry-run` (`add`, `set`, `assign`, `rename`, `reference`, `remove`, `import`). The terminal UI has a glossary view in the command center (`view: glossary`), and `okf prime` adds a part `Project language` for a root with a `[register]` table. See [Glossary](https://rierek.github.io/okf-cli/features/glossary/).
- **`okf adopt`** moves project Markdown files into a bundle with git, frontmatter and relative links. It replaces the skill script `adopt-files.py`.
- **Published copies and external bundles are read-only for writers (D81).** `migrate`, `rename`, `reindex` and the tag verbs refuse to write into a bundle listed under `[published]` or `external` in `.okf.toml`. They exit 2; for a published copy they name the source in the hull, make the change there.
- **Embeddings** use any OpenAI-compatible `/v1/embeddings` endpoint. The configuration names the environment variable of the key, never the key.
- **Readable output.** Commands print tables with title-case headers and close with a summary line such as `list: 12 concepts`. State words (for example `ok`, `stale`, `would`) get Catppuccin colour on a terminal only; `NO_COLOR` turns it off, and a pipe stays plain. Where one next command exists, the last line is `Next: <command>`, and `--json` carries the same step as the envelope key `next`. Page content and exports (`read`, `info`, `sync-export`, `glossary export`) stay verbatim. See the [output guideline](https://rierek.github.io/okf-cli/reference/output-guideline/).
- **Terminal UI.** `okf tui` has one keymap and one layout for every view. The view keys `S`, `L`, `T`, `Y` and `B` switch straight to Search, Glossary, Tags, Types and Buffer; `esc` steps back out of a view. Typing in the query field searches the lexical index live; `enter` runs the hybrid search, and the result title names the search mode (`lexical` or `semantic`). The `Preview` pane of Search, Buffer and Glossary shows the concept as cards; grey is left for the placeholders of text inputs. Every filter-bar menu and the root menu filter as you type. One or several roots can be searched at once. `r` opens the refresh dialog: `l` rebuilds the lexical index, `s` embeds the missing concepts, `r` does both.
- **Homebrew installs a prebuilt binary.** `brew install rierek/tap/okf-cli` installs the release binary for your platform and the agent skill. It builds nothing and needs no `go`, `just` or `uv`.

## Also new

- `okf check --mount <path>` checks a hull source as the bundle at `<path>` of its catalogue. Catalogue rules (`kc/*`) run only under the catalogue marker or with `--mount`.
- Drift (`kc/trust/drift`) is measured where the author works. Files that `[published]` or `external` make read-only are skipped; their drift shows in the source hull. A commit that changes only link destinations is no body change.
- `okf migrate` finds `unreadable-frontmatter` and `not-utf-8` files. Both block the version bump of their bundle.
- `okf rule <id>` shows the spec section, the short text and the fix hint of a rule from one registry.
- `--as-of <instant>` pins the clock of every command.

## What is in this release

okf-cli reads, checks and writes OKF spec 0.3 like the reference validator and migrates 0.2 bundles, hull sources and the live catalogue to 0.3 with honest trust tiers, as the core of release 0.3.0.

## Changes

- [OKFT-b867] Every okf command prints readable, formatted output for humans and agents and names the next step where one exists, after one written output guideline.
- [OKFT-20d0] Shared building blocks: the okflink locator for links and path fields, spec value parsing incl. --as-of, the concept set per spec, and the fixtures plus validate.py code-to-rule map that defines conformance.
- [OKFT-lqn2] okf check gives the reference verdict on every bundle: version-keyed rule registry, full validate.py code map, path-field checks, registry texts with okf rule, check --mount for hull sources.
- [OKFT-4ijg] Every reader and writer goes through the locator; rename, reindex and tag verbs write only spec 0.3 forms, bundle metadata per 8.1, writers refuse in published catalogue copies.
- [OKFT-k021] okf migrate up to 0.3 with D74/D79 steps and guards, own-name link rewrite, refusal scope, byte preservation, okft with own root, rehearsal R-0 on a catalogue clone and R-0b per hull.

## Fixes

- [OKFT-xkmx] okf mcp writes every pending reply before it exits on stdin EOF, so piped requests get their answers.
- [OKFT-sv1x] The approval-shot recorder removes stale /tmp/okf-shot-* work dirs reliably, so a rerun no longer fails with EEXIST symlink.

## Upgrade notes

1. Run `brew update && brew reinstall okf-cli`. Check that the new binary is the first `okf` on `PATH` with `type -a okf`, and that `okf --version` prints `okf-cli 0.3.0 (OKF spec 0.3)`.
2. Run `okf install --apply` again, so skills, the MCP entry and the completion scripts point at the new version.
3. Rule IDs change. `okf/trust/drift` is now `kc/trust/drift`: rename the entry in `ignore_rules` of your `.okf.toml`. Five rules are gone: `kc/supersede/resolves`, `kc/supersede/scope`, `okf/frontmatter/type-nonempty`, `okf/provenance/sources-shape` and `okf/type/reserved-no-type` (plus `kc/link/crosslink-format`, see note 5). Remove them from `ignore_rules`. Some checks moved into `okf/` rules (for example `superseded_by` under `okf/link/path-field`). 25 new `okf/` rules bring new findings on existing bundles; read `okf rule <id>` for each.
4. The first `sync-update` after the migration reports `reformatted`: it rewrites materialised canon blocks to the new link form.
5. Replace calls of `fix-crosslinks` with `okf migrate --step links`. A script that reads `timestamp` reads `generated.at` after the migration.
6. Migrate with the guide [Migrate to OKF 0.3](https://rierek.github.io/okf-cli/use-cases/migrate-to-okf-0-3/): commit, dry run, `--apply`, commit, `okf check`, second run with 0 changes. A bundle keeps its declared version while it holds a file with unreadable frontmatter, a file that is not UTF-8, an ambiguous link or a link that only a 0.2 fallback resolves. Fix these, then run the migration again.
7. The JSON envelope gains the key `next` (additive), between `warnings` and `error`: the order is command, ok, data, warnings, next, error. Its value is the next command or action, or `null`. A script that compares the exact envelope keys must allow it.
