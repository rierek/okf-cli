# okf-cli 0.3.0 — OKF spec 0.3 and okf migrate

Release 0.3.0 implements OKF spec 0.3. Release page: <https://rierek.github.io/okf-cli/releases/v0-3-0/>.

Versioning: major and minor of okf-cli follow the OKF spec version (spec 0.3, so okf-cli 0.3.x). Only the patch number counts CLI releases.

## Why

OKF spec 0.3 appeared on 2026-11-18. It changes how bundles link, who is named as author, and what counts as a concept. okf-cli 0.3.0 reads, checks and writes spec 0.3 and gives the same verdict as the reference validator. It also brings the first migration tool: `okf migrate` moves 0.2 bundles, hull sources and whole catalogues to 0.3 without lowering a trust tier.

## What changes for you

- **Link form (spec section 6).** A link or path field that starts with `/` is rooted at the bundle. A path without `/` starts at the directory of the file. Links between bundles are relative (`../<bundle>/<path>.md`). The catalogue-wide form `/<bundle>/<path>.md` is gone. `rename`, `reindex` and the tag verbs write only the new forms.
- **`generated` replaces `timestamp`.** A concept names its author in `generated: {by, at}`. `okf migrate` converts `timestamp` and never guesses the actor: you pass it with `--actor`.
- **The honesty rule.** An agent that changes the content of a file sets `generated` to its own actor and the current time. The trust tier then drops until a person confirms the file again. Typo fixes, renames, reindex and tag changes leave `generated` alone. `okf migrate` never lowers a tier.
- **Migration path.** Commit the catalogue, run `okf migrate` as a dry run, read the plan, run it again with `--apply`, commit, then run `okf check` and a second `okf migrate`. The second run plans 0 changes. A hull source migrates with `--mount`. The guide is [Migrate to OKF 0.3](/okf-cli/use-cases/migrate-to-okf-0-3/).
- **`fix-crosslinks` is removed**, together with the rule `kc/link/crosslink-format`. `okf migrate --step links` rewrites old links; `kc/link/legacy-link` reports what is left.
- **`okf --version`** prints `okf-cli 0.3.0 (OKF spec 0.3)`. `okf prime` and the MCP server report the same line.
- **One Go binary.** The Python CLI is retired. Homebrew, skills, hooks and the MCP server run the Go binary.
- **Embeddings** use any OpenAI-compatible `/v1/embeddings` endpoint. The configuration names the environment variable of the key, never the key.

## Also new

- `okf check --mount <path>` checks a hull source as the bundle at `<path>` of its catalogue. Catalogue rules (`kc/*`) run only under the catalogue marker or with `--mount`.
- `okf reindex` writes by default. `--check` is the dry run.
- Drift (`kc/trust/drift`) is measured where the author works. Files that `[published]` or `external` make read-only are skipped; their drift shows in the source hull. A commit that changes only link destinations is no body change.
- `okf migrate` finds `unreadable-frontmatter` and `not-utf-8` files. Both block the version bump of their bundle.
- `okf rule <id>` shows the spec section, the short text and the fix hint of a rule from one registry.
- `--as-of <instant>` pins the clock of every command.

## What is in this release

okf-cli reads, checks and writes OKF spec 0.3 like the reference validator and migrates 0.2 bundles, hull sources and the live catalogue to 0.3 with honest trust tiers, as the core of release 0.3.0.

## Changes

- [OKFT-lqn2] okf check gives the reference verdict on every bundle: version-keyed rule registry, full validate.py code map, path-field checks, registry texts with okf rule, check --mount for hull sources.
- [OKFT-20d0] Shared building blocks: the okflink locator for links and path fields, spec value parsing incl. --as-of, the concept set per spec, and the fixtures plus validate.py code-to-rule map that defines conformance.
- [OKFT-4ijg] Every reader and writer goes through the locator; rename, reindex and tag verbs write only spec 0.3 forms, bundle metadata per 8.1, writers refuse in published catalogue copies.

## Upgrade notes

1. Run `brew update && brew reinstall okf-cli`. Check that the new binary is the first `okf` on `PATH` with `type -a okf`, and that `okf --version` prints `okf-cli 0.3.0 (OKF spec 0.3)`.
2. Run `okf install --apply` again, so skills, the MCP entry and the completion scripts point at the new version.
3. The rule `okf/trust/drift` is now `kc/trust/drift`. Rename the entry in `ignore_rules` of your `.okf.toml`.
4. The first `sync-update` after the migration reports `reformatted`: it rewrites materialised canon blocks to the new link form.
5. Replace calls of `fix-crosslinks` with `okf migrate --step links`. A script that reads `timestamp` reads `generated.at` after the migration.
6. Migrate with the guide [Migrate to OKF 0.3](/okf-cli/use-cases/migrate-to-okf-0-3/): commit, dry run, `--apply`, commit, `okf check`, second run with 0 changes. A bundle with unreadable frontmatter or a file that is not UTF-8 keeps `okf_version: "0.2"` until you fix the file.
