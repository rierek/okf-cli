# Maintain a catalogue

Ongoing care of an existing catalogue. Every command takes `--root <catalogue>`. `<target>` means `<bundle>` or `<bundle>/<subdir>`; omitted, the command covers the whole catalogue.

## Contents

- 1. Orient
- 2. Retrieve
- 3. Conformance: check
- 4. Listings: reindex
- 5. Search indexes
- 6. Tags
- 7. Rename or move a concept
- 8. Move, rename or merge a directory or bundle
- 9. Archive and restore
- 10. Links
- 11. Placeholders
- 12. Stale content
- 13. Graph view
- 14. Health routine (checklist)
- Failure modes

## 1. Orient

```bash
okf --root <catalogue> prime
okf --root <catalogue> index --full
okf --root <catalogue> info
okf --root <catalogue> recent --limit 20
```

- `prime`: usage guide, command list, catalogue state and bundle list. `--compact` for a short form, `--full` adds types and tags per bundle, `--check-semantic` counts semantic index coverage exactly.
- `index`: a table with one row per bundle and the summary `index: <n> bundles`. `index <bundle>` prints its `index.md`; `--full` prints description, concept count, directories, types and tags.
- `info`: `TYPES.md` and `PROPERTIES.md`.
- `recent`: newest concepts first, dated by the git commit that added them. Needs git (exit 1 when the git binary is missing, exit 2 when the catalogue root is no git repository); uncommitted concepts appear undated at the end.
- `--json` exists on every command and prints one line, the envelope `{command, ok, data, warnings, next, error}`, and nothing else on stdout. `data` is the result, `warnings` the notes that text mode prints as `note:` lines on stderr, `next` the one next command or action (`null` when none), `error` is `null` or `{kind, code, message}` with `code` equal to the exit code. A failure that has a result keeps it in `data` (`check` findings, `sync-status` rows, the candidates of an ambiguous `read --section`). Read success from `ok`.

## 2. Retrieve

```bash
okf --root <catalogue> find "<query>" --where "path ~ <target>/ and type = <Type> and tag = <tag>" --limit 10
okf --root <catalogue> list --where "type = <Type> and path ~ <target>/"
okf --root <catalogue> toc <bundle>/<concept-id> --level 0
okf --root <catalogue> read <bundle>/<concept-id>
okf --root <catalogue> refs <bundle>/<concept-id>.md
okf --root <catalogue> wikilinks <target> --unresolved
```

- `find`: ranked search over two arms, a lexical index (FTS5/BM25) and an optional semantic index. `rank: N` is the list position; `provenance:` names the arm. `--breakdown` adds raw `score:` and `contrib:` lines. `--where` filters; `archived in (true, false)` in it also searches `_archive/` (lexical arm only). Quote multi-word queries. With a semantic index and `VOYAGE_API_KEY` set, the query goes to the configured embedding endpoint (section 5).
- `list`: complete, unranked set. Requires `--where`.
- `--where "<expr>"` is the one filter on `find`, `list`, `recent`, `merge-tags`, `remove-tags` and `normalize-tags`: `field op value` with op one of `=` `!=` `<` `<=` `>` `>=` `~` (contains), or `field in (a, b)`, joined by `and`, `or`, `not` and parentheses. Fields: `type`, `tag`, `path` (`<bundle>/<concept-id>`), `archived` (`true` or `false`), `tier` (`unverified`, `machine-confirmed` or `human-reviewed`), `staleness` (`fresh`, `stale` or `malformed`), `status` (an absent status is `stable`) and any frontmatter key (nested: `a.b`; through lists: `verified.by`, `sources.resource`). The timestamp keys `generated.at`, `verified.at`, `stale_after`, `usage_window.from`/`to` and `sources.last_modified` compare as instants and take an RFC 3339 date-time with an offset or a date (00:00 UTC), for example `stale_after < 2026-10-01T00:00:00Z` or `stale_after < 2026-10-01`; any other value is exit 2. Quote a value holding spaces or `+`: `'a b'`. A malformed expression exits with code 2.
- `toc`: headings, default h2 only; `--level 0` prints the full tree. A bare `<bundle>` resolves to its `index.md`.
- `refs`: inbound and outbound markdown links of one file. Give the path with `.md`, relative to `--root`. `--in` or `--out` limits the direction.
- A result with a `superseded_by:` line is an outdated decision: read the target.
- Report "not in the catalogue" only with the query, the scope and the index state (`prime`).

## 3. Conformance: check

```bash
okf --root <catalogue> check <target>
okf --root <catalogue> check <target> --strict
okf --root <catalogue> check <target> --json
okf --root <catalogue> check <target> --ignore 'kc/*' --ignore okf/frontmatter/parseable
okf --root <catalogue> check <target> --types <path to TYPES.md>
okf --root <hull>/okf check --mount <catalogue>/<bundle>   # a source outside the catalogue: catalogue profile, its TYPES.md and `.okf.toml`, links to its sibling bundles; paths stay source-relative
```

Output: a summary table (rule, severity, count, what to do; errors first, then warnings, then info, each by count), the findings grouped by rule as tables of path and message, then `OK — 0 violations` or `<n> VIOLATIONS (<counted severities>) · also listed: <the others>`, then `Next: <command>` as the last line where one command clears a rule; every group carries the rule ID of the table below. Only findings that count are numbered: an error always, a warning only under `--strict`. Exit 4 (non_conformant) when any finding counts. `--strict` counts warnings toward the exit code; every finding keeps its severity. `--json` prints the envelope, with the findings as `data.findings`, a list of `{rule, severity, path, message, spec, profile, fix}` (`profile` is `OKF` or `local`), and one row per rule as `data.summary`, a list of `{rule, severity, profile, count, fix}`; a run with counting findings has `ok` false and `error.kind` `non_conformant`, and `data.findings` still lists them. `--ignore <pattern>` (repeatable) and the `.okf.toml` key `ignore_rules` (array of patterns) suppress rules: a pattern ending in `*` matches every rule ID with that prefix (`kc/*`, `okf/link/*`), any other pattern only the identical ID; a suppressed finding neither prints nor counts, with or without `--strict`. An `ignore_rules` that is not an array of strings suppresses nothing and prints a `note:` line on stderr (with `--json`: an entry of `warnings`). `--types` overrides the type vocabulary source. A target that is not a directory fails with `not a directory`. Fix the findings, then rerun `check` until it is clean.

| Rule | Severity | Trigger | Fix |
|---|---|---|---|
| `okf/frontmatter/parseable` | error | The `---` block of a non-reserved `.md` does not parse as a YAML mapping, or is not closed | Fix the block |
| `okf/frontmatter/duplicate-key` | error | A mapping of the block repeats a key | Delete or rename it |
| `okf/concept/not-concept` | warning | A non-reserved `.md` has no frontmatter or no non-empty `type`, so the checks skip it (`readme.md` and `index-map.md` are exempt in the local profile) | Add `type` |
| `okf/frontmatter/string-value` | warning | `type`, `title`, `description`, `status` or the root `okf_version` parses as a number, boolean or list | Quote it |
| `okf/frontmatter/tags-list` | warning | `tags` is a string (read as one tag) or no list | Write a YAML list |
| `okf/frontmatter/extension-prefix` | info | Keys outside the spec key set without the `x-` prefix | Rename to `x-<name>` |
| `okf/reserved/index-frontmatter` | error | An `index.md` below the bundle root has a frontmatter block | Remove the block |
| `okf/reserved/log-frontmatter` | error | A `log.md` has a frontmatter block | Remove the block |
| `okf/reserved/log-heading` | error | A `## ` line of a `log.md` is no `YYYY-MM-DD` date | Write the date |
| `okf/reserved/log-order` | warning | A `log.md` does not run newest date first | Reorder the dates |
| `okf/bundle/root-index` | warning | The bundle has no root `index.md`, or it has no frontmatter or no `okf_version` | Add them |
| `okf/bundle/version` | info | The bundle declares `okf_version` 0.2 or older, or none | `okf migrate` (migrate-bundle-to-v0.3.md) |
| `kc/name/filename-chars` | error | `# ^ [ ] \| \ : ? * " < > %` in a file name | `rename` |
| `kc/asset/placement` | error | Non-markdown file outside `<bundle>/assets/` | Move it into `assets/` |
| `okf/provenance/source-resource` | warning | A `sources` entry is no mapping or lacks a non-empty `resource` (a single mapping counts as a list of one) | Fix the entry |
| `okf/provenance/source-id` | warning | Two `sources` entries share an `id` | Make the ids unique |
| `okf/provenance/footnote` | warning | The prose cites a footnote `[^x]` with no `sources` entry of `id: x` (once per label; code is skipped) | Add the source or drop the footnote |
| `okf/provenance/usage-count` | warning | A `usage_count` without a `usage_window` on its entry or the concept | Add the window |
| `okf/provenance/usage-window` | warning | A `usage_window` is no mapping with non-empty `from` and `to` | Write `{ from, to }` |
| `okf/trust/generated`, `okf/trust/verified` | warning | `generated` is not a mapping with a non-empty `by`; a `verified` entry is not a mapping with non-empty `by` and `at` | Fix the field |
| `okf/lifecycle/status` | warning | `status` is set and is not `draft`, `stable` or `deprecated` | Use one of the three |
| `okf/lifecycle/superseded-by` | warning | `superseded_by` is set and `status` is not `deprecated` | Set the status or drop the key |
| `okf/format/actor`, `okf/format/timestamp` | warning | `generated.by`, `verified[].by` or `sources[].author` is not `<producer>/<version>` or `<scheme>:<id>`; a timestamp key (including `stale_after`) is not an RFC 3339 date-time with an offset or a date | Fix the value |
| `okf/format/date-only` | warning | `generated.at` or `verified[].at` is a date, not a date-time | Write a date-time |
| `okf/computation/runtime` | warning | Type `Attested Computation` without a non-empty `runtime` | Add `runtime` |
| `okf/computation/block` | warning | An Attested Computation has neither a `computation` field nor a fenced block in its `Computation` section, or both | Keep one of them |
| `okf/computation/single-block` | warning | Without a `computation` field, the `Computation` section holds more than one fenced block | Keep one block |
| `okf/computation/parameters` | warning | A `parameters` entry lacks `name` or `type` | Complete the entry |
| `okf/computation/contract` | warning | `executor` or `attester` is no mapping with a `resource`, or `executor.receipt` is no list | Fix the mapping |
| `okf/computation/attester` | info | An Attested Computation has no `attester` | Add one to show values as attested |
| `okf/link/path-field` | warning | A path field (`resource`, `superseded_by`, `sources[].resource`, the computation family of an Attested Computation, a root `license` that is no SPDX expression) names no file of the bundle, host paths like `~/x` included | Fix the path |
| `okf/link/path-field-fallback` | warning | A bare path field holds only from the bundle root, in a bundle that declares 0.2 or nothing | Write it with a leading `/` |
| `kc/sync/block` | error | Consumer copy edited, orphaned or malformed | `sync-status` names the state. Edited: move the change into the canon owner, then `sync-update --apply --force`. Owner gone or markers broken: delete the whole consumer copy, then `sync-insert` again. A code fence that never closes on a page with sync markers hides the blocks behind it: close the code fence |
| `kc/sync/canon-block` | error | Unclosed `okf:canon` block or duplicate block id | Fix the canon owner markers |
| `kc/ctx/type`, `kc/ctx/slug`, `kc/ctx/row-format`, `kc/ctx/mode`, `kc/ctx/required-positions`, `kc/ctx/reference-position`, `kc/ctx/duplicate-entry`, `kc/ctx/dead-entry` | error | One problem kind of a `_ctx/<slug>.md` file each | `ctx check` |
| `kc/ctx/empty-description`, `kc/ctx/archived-entry`, `kc/ctx/stale-entry` | warning | Empty description; entry under `_archive/`; member newer than the ctx file (only `ctx check --stale`) | `ctx check` |
| `kc/type/registered` | warning | Type not in `TYPES.md` (only when `TYPES.md` exists) | Register it or change the type |
| `kc/tag/registered` | warning | Tag not in `TAGS.md` (only when `TAGS.md` exists) | Section 6 |
| `kc/frontmatter/english-keys` | warning | Non-English frontmatter key from a fixed list | Rename the key |
| `okf/link/resolves` | warning | A body link to a place in the own bundle names no file; images, code, anchors, URLs and links out of the bundle are skipped | Fix the link target |
| `kc/link/resolves` | warning | A link or path field into another bundle of the catalogue names no file | Fix the link target |
| `kc/link/legacy-link` | info | A `/<bundle>/…` link of a bundle that declares 0.2 or nothing holds only from the catalogue root | `okf migrate` |
| `kc/frontmatter/tags-block-form` | warning | Inline `tags: [a, b]` | `normalize-tags --apply` |
| `kc/markup/xml-like-tags` | warning | Bare `<placeholder>` outside code | `fix-xml-tags` |
| `kc/link/wikilink-resolvable` | warning | Unresolved or ambiguous `[[...]]`; only for bundles listed in `.okf.toml` `wikilink_checked_bundles = ["<bundle>"]` | Fix the link |
| `kc/sync/stale` | warning | Canon owner changed | `sync-update --apply` |
| `kc/asset/entry-file-description` | warning | Bundle entry file (`INDEX-MAP.md`, else `index.md`) without H1, or a bundle with neither a `description` in the frontmatter of `index.md` nor an intro paragraph | Add them |
| `okf/lifecycle/stale-after` | info | `stale_after` has passed (compared as an instant against one UTC `now` per run; `--as-of` pins it) | Re-check the concept, then set a new `stale_after` or `status: deprecated` |
| `okf/trust/current` | info | Every valid `verified` event is older than `generated.at`, so the concept reads as unverified | Verify it again |
| `kc/trust/drift` | warning | The body changed in a commit after `generated.at` that did not change `generated.at`; frontmatter-only commits and renames do not count; local profile only; needs git, else one note | Regenerate or review the concept, then set a new `generated.at` |

Limits: `check` does not parse YAML (only the delimiters), does not see wikilinks unless opted in and does not report directories without `index.md`. It applies the provenance, trust, lifecycle, format and computation rules (`okf/provenance/*`, `okf/trust/*`, `okf/lifecycle/*`, `okf/format/*`, `okf/computation/*`) to every bundle, whatever version it declares. `check` never writes; record a confirmation with `verify`, never by editing `verified` for the sake of a clean `check`.

## 4. Listings: reindex

```bash
okf --root <catalogue> reindex <target> --check
okf --root <catalogue> reindex <target>
okf --root <catalogue> reindex <target> --init --check
okf --root <catalogue> reindex <target> --init
```

- `reindex` rewrites the block between `<!-- okf:index -->` and `<!-- /okf:index -->` in every `index.md` (one level) and `INDEX-MAP.md` (whole subtree) under the target, from each concept's `title` and `description`. Subdirectories are listed only when they carry an `index.md`.
- `--check` writes nothing, prints a table of `stale` and `uncovered` paths and the summary `reindex: <n> stale, <n> uncovered, <n> without markers`, and exits 5 (drift) when any exist. `uncovered` = an `index.md` without markers in a directory that holds concepts.
- `--init` creates a missing `index.md` for the named target and converts marker-less `index.md` files in the subtree that hold a single bullet-list section. It replaces that hand-written list with an empty marker block, then the normal run fills it. Multi-section indexes are skipped and flagged; `--force` also flattens pure heading-and-bullet multi-section lists. Preview with `--init --check`. When the target is a bundle root, a created `index.md` starts with `okf_version` and `title`; an existing one gets a missing `title` (from the H1) and `description` (from the intro paragraph) without any other change, and a root `index.md` without frontmatter also prints a note to run `okf migrate` for the version. Subdirectory indexes never get frontmatter.
- A deliberately hand-curated `index.md` stays out of `uncovered` when it contains `<!-- okf:index-exempt -->`.
- Run `reindex <bundle>` after adding, renaming or retitling a concept, and after creating a subdirectory.

## 5. Search indexes

```bash
okf --root <catalogue> build-index --if-stale
okf --root <catalogue> build-semantic-index --if-stale
okf --root <catalogue> prime --check-semantic
```

- Lexical index: `<catalogue>/.fts/fts.sqlite`, local, no network. Without it `find` falls back to a substring scan. When stale, `find` prints `note: lexical index is stale` on stderr and misses recent changes. Rebuild after every batch of writes. `--if-stale` skips a rebuild when current.
- Semantic index (optional): `<catalogue>/.tagvec/tag_vectors.sqlite`. Building it sends the title and body of every concept to the embedding endpoint of `[embedding]` in the user config (default: Voyage AI), and afterwards `find` sends each query there. A local endpoint sends nothing to a third party. Ask the user before the first build and before searching a catalogue that has one on a remote endpoint. Without consent, prefix commands with an empty key variable, for the default `VOYAGE_API_KEY= okf --root <catalogue> find "<query>"`.
- Without the variable named in `key_env`, `build-semantic-index` prints `note: semantic index build skipped (<VAR> not set)` (default `VOYAGE_API_KEY`) and builds nothing. It embeds only missing or changed concepts, so after an interruption run the same command again. `--if-stale` skips when every concept is embedded.
- `prime --check-semantic` prints `semantic index: complete`, `partial` or `absent`.
- A miss in `find` is a coverage question first: check both index states in `prime` before blaming the ranking.
- In git catalogues, list `.fts/` and `.tagvec/` in `.gitignore`.

## 6. Tags

```bash
okf --root <catalogue> tags
okf --root <catalogue> tags --singletons
okf --root <catalogue> tags <candidate> <candidate>
okf --root <catalogue> tags --validate <tag> <tag>
okf --root <catalogue> tags --register <tag> "<description>"
okf --root <catalogue> merge-tags <old> <old2> --into <new> --where "path ~ <target>/"
okf --root <catalogue> remove-tags <tag> --where "path ~ <target>/"
okf --root <catalogue> normalize-tags --where "path ~ <target>/"
```

- `tags`: every tag in use with its count. `--singletons`: tags used once, the merge candidates.
- `tags <candidate>`: fuzzy search against the tags in use, `--limit` per candidate (default 8).
- `TAGS.md` present = closed vocabulary. `--validate` exits 4 (non_conformant) and prints a table of tag and status (`ok` or `missing`) and `tags: <n> tags checked, <n> unknown`; without `TAGS.md` it prints `tags: no TAGS.md, closed vocabulary not enabled`.
- `--register <tag> "<description>"` writes to `TAGS.md` at once, no preview (description required, one line, at most 150 characters, no `|`); repeat the option for several tags. It also tries a local embedding service; a stderr `warning: auto-embed skipped` is harmless.
- `merge-tags`, `remove-tags` and `normalize-tags` preview; add `--apply` to write. `normalize-tags` converts inline `tags: [a, b]` to a block list.
- After merging or removing, delete the obsolete entries (rows or blocks) from `TAGS.md` by hand, then run `check`.

## 7. Rename or move a concept

```bash
okf --root <catalogue> refs <bundle>/<old>.md
okf --root <catalogue> wikilinks <bundle>
okf --root <catalogue> rename <bundle>/<old>.md <bundle2>/<new>.md
okf --root <catalogue> rename <bundle>/<old>.md <bundle2>/<new>.md --apply
okf --root <catalogue> check
```

- Both paths must be `.md` concept files under the catalogue root. The destination may be in another bundle; missing directories are created, but their `index.md` is not (create it first).
- `rename` moves the file, rewrites every inbound markdown link, every unambiguous wikilink, ctx entries and canon `source=` attributes, rewrites the file's own outbound links on a bundle change, and reindexes the affected bundles.
- The preview counts inbound, outbound and wikilink rewrites and `skipped-ambiguous` wikilinks. Read it before `--apply`.
- It uses `git mv` and stages the move. Outside git it moves the file and prints `untracked — git declined`.
- `--force` overwrites an existing destination and proceeds when wikilinks would turn ambiguous.
- A source under `_archive/` is refused: use `archive --restore`.

## 8. Move, rename or merge a directory or bundle

`rename` moves single concept files only. Move a directory one concept at a time, so every link, ctx entry and consumer copy follows:

1. Create the destination directory with `mkdir -p <catalogue>/<new-bundle>/<new-dir>` and write its `index.md` (H1, intro sentence, `## Contents`, marker pair). A new bundle also needs `<catalogue>/<new-bundle>/index.md` in the same shape.
2. Record hand-written links to the old listing: `okf --root <catalogue> refs <bundle>/<old-dir>/index.md --in`. Hits from generated listings disappear by themselves.
3. List the files with `ls <catalogue>/<bundle>/<old-dir>`. For each concept except `index.md`, preview, then apply:

   ```bash
   okf --root <catalogue> rename <bundle>/<old-dir>/<concept>.md <new-bundle>/<new-dir>/<concept>.md
   okf --root <catalogue> rename <bundle>/<old-dir>/<concept>.md <new-bundle>/<new-dir>/<concept>.md --apply
   ```

   A nested directory: run steps 1 to 4 for it first.
4. Only `index.md` is left: delete it and the directory. Git catalogue: `git -C <catalogue> rm -f <bundle>/<old-dir>/index.md` (`-f` because `rename` already rewrote its listing). Otherwise: `rm <catalogue>/<bundle>/<old-dir>/index.md`, then `rmdir <catalogue>/<bundle>/<old-dir>`. A listing file is not a concept, so hard rule 4 does not apply.
5. For each hand-written link from step 2: edit the link by hand so that it resolves from the file that holds it (`rewrite-path` cannot do this: the relative target differs per file).
6. `okf --root <catalogue> reindex <bundle>` and `okf --root <catalogue> reindex <new-bundle>`.
7. Verify with `check`, `reindex <new-bundle> --check`, `wikilinks --unresolved` and `ctx check`. Done when all are clean; otherwise fix and rerun step 7.

- Rename a bundle: move every directory and every root concept of `<bundle>` into `<new-bundle>` this way, then delete `<bundle>/index.md` (and `INDEX-MAP.md`) and the empty directory as in step 4.
- Merge bundle A into bundle B: the same with B as destination. First compare the file names of both: `rename` refuses an existing destination without `--force`.

## 9. Archive and restore

```bash
okf --root <catalogue> archive <bundle>/<concept-id>.md
okf --root <catalogue> archive <bundle>/<concept-id>.md --apply
okf --root <catalogue> archive --restore _archive/<bundle>/<concept-id>.md --apply
```

- `archive` moves the concept to `_archive/<bundle>/<concept-id>.md`, rewrites inbound links to the new path and reindexes. The report starts with the number of active concepts that still link to it.
- Archived concepts are hidden from `find` and `list` unless the `--where` expression names `archived`, for example `archived in (true, false)`; the semantic arm never covers them. `check` and `index` skip `_archive/`.
- A ctx entry that now points into `_archive/` gives a `kc/ctx/archived-entry` warning: drop or replace it.
- `--restore` reverses the move and the link rewrites. One concept per call.

## 10. Links

```bash
okf --root <catalogue> wikilinks <target> --unresolved
okf --root <catalogue> rewrite-path "<old path>" "<new path>" --check
okf --root <catalogue> rewrite-path "<old path>" "<new path>"
```

- A link must resolve from the file that holds it: `other.md` or `../<subdir>/other.md` inside a bundle, `../<bundle>/<subdir>/other.md` across bundles. `check` reports a missing target (`okf/link/resolves`, `kc/link/resolves`) and a link of the old catalogue-wide form `/<bundle>/…` in a bundle that declares 0.2 or nothing (`kc/link/legacy-link`). Repair the first by hand; `okf migrate` rewrites the second (migrate-bundle-to-v0.3.md). `rename`, `archive` and `reindex` write relative links themselves.
- `wikilinks` reports `[[...]]` links as `resolved`, `ambiguous` or `unresolved`. `refs` never sees wikilinks and `check` only for opted-in bundles; run `wikilinks` before renaming a concept that wikilinks may target.
- `rewrite-path` replaces a literal string in `.md`, code and config files under `--scan-root <dir>` (default `--root`). It matches only where the string is not glued to letters, digits, `_`, `.`, `/` or `-`, so `../<old>` does not match `<old>`, and a directory prefix such as `/<bundle>/` matches nothing. It skips `.git`, `node_modules` and dot-directories, resolves nothing and does not reindex. Use it for mentions outside link targets, in code and config, that `rename` cannot reach; it does not fit relative links, which differ per file.

## 11. Placeholders

```bash
okf --root <catalogue> fix-xml-tags <target> --check
okf --root <catalogue> fix-xml-tags <target>
```

Wraps bare `<tag>` and `<tag>.<tag2>` placeholders outside code in backticks (warning `kc/markup/xml-like-tags`).

## 12. Stale content

`check` reports `okf/lifecycle/stale-after` for every concept whose `stale_after` has passed, and `list --where "staleness = stale"` (or `find`, `recent`) selects them; `tier` and `staleness` (`fresh`, `stale` or `malformed`) are also keys of every concept record in `--json` output. To list the values yourself, use POSIX tools and compare each `stale_after` with the current UTC time; a concept is stale when now is at or past that instant:

```bash
okf --root <catalogue> list --where "staleness = stale"
grep -rn --include='*.md' '^stale_after:' <catalogue>/<bundle>
grep -rln --include='*.md' '^status: deprecated' <catalogue>/<bundle>
date -u +%Y-%m-%dT%H:%M:%SZ
```

Re-check a stale concept against its `sources` with the user, then update `generated` and `stale_after` per write-concepts.md and record the check with `okf --root <catalogue> verify <bundle>/<concept> --by human:<id>` (only for a real check; `--by` is `human:<id>`, `process:<id>` or `<producer>/<version>`; it appends one `{by, at}` entry and changes nothing else), or set `status: deprecated`.

## 13. Graph view

```bash
okf --root <catalogue> visualize <bundle> --out <path outside the catalogue>.html
```

Writes a concept graph that embeds the body of every concept, at once and without preview. The default path `<bundle>/assets/viz.html` puts that copy inside the bundle, where it gets committed or published: always pass `--out` with a path outside the catalogue. Opening the file loads scripts from public CDNs.

## 14. Health routine (checklist)

Run periodically and before a release of the catalogue. Copy into your task list (todo tool or scratch list), tick one by one:

- [ ] `okf --root <catalogue> check --strict` -> done when `OK — 0 violations` -> on failure: fix per section 3, rerun
- [ ] `okf --root <catalogue> reindex <bundle> --check`, per bundle -> done when it reports `0 stale, 0 uncovered` -> on failure: `reindex <bundle>` (stale) or add the marker pair (uncovered), rerun
- [ ] `okf --root <catalogue> check --strict` shows no `okf/link/*`, `kc/link/*` or `okf/bundle/version` finding -> done when none is left -> on failure: fix the links by hand, or run `okf migrate` for a bundle on an old version, rerun
- [ ] `okf --root <catalogue> wikilinks --unresolved` -> done when `0 ambiguous, 0 unresolved` -> on failure: fix the links, rerun
- [ ] `okf --root <catalogue> sync-status` -> done when exit 0 -> on failure: section 3, `kc/sync/block` and `kc/sync/stale` rows, rerun
- [ ] `okf --root <catalogue> ctx check --stale` -> done when `OK — 0 violations` and every stale warning is reviewed -> on failure: context-bundles.md failure modes, rerun
- [ ] `okf --root <catalogue> tags --singletons` -> done when each listed tag is merged or kept on purpose
- [ ] Stale content (section 12) -> done when every past `stale_after` is reported to the user
- [ ] `okf --root <catalogue> build-index --if-stale` -> done when it prints `indexed` or `index is current`

## Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| `find` returns nothing for an existing concept | Stale or missing lexical index, or concept archived | `build-index`; add `--where "archived in (true, false)"` |
| `list` prints `(error: pass --where, e.g. --where 'type = Runbook')` | `list` needs a filter | Add `--where`, or use `find` |
| `refs: target not found` | Path without `.md`, or not relative to `--root` | Pass `<bundle>/<concept-id>.md` |
| `refs --scan-root <dir>` marks existing targets `[missing]` | With `--scan-root`, `/`-links resolve against that directory | Read only inbound links from outside the catalogue; run `refs` without `--scan-root` for the rest |
| `recent: catalogue root is not a git repository` | `recent` dates concepts from git | Use `list` or `find` |
| `rename: both paths must live under the catalogue root` | Source or destination outside `--root` | Move outside files with `git mv`, then fix links with `rewrite-path` |
| `rename: source lies under _archive/` | Archived source | `archive --restore` |
| `rename: destination exists (use --force to overwrite)` | Target file exists | Choose another name, or `--force` once the user confirms the overwrite |
| Moved file not in the catalogue `git status` | Bundle is a symlink into another repository | Commit in `git -C <catalogue>/<bundle> rev-parse --show-toplevel` |
| `check` clean but links broken in Obsidian | Wikilinks are invisible to `check` | `wikilinks --unresolved`, or opt in via `wikilink_checked_bundles` |
| Unscoped `check` reports directories that are not knowledge | Every top-level directory not starting with `.` or `_` is a bundle | Scope `check <bundle>`, or prefix scratch directories with `_` |
