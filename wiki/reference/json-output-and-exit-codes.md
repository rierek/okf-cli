---
title: "JSON output and exit codes (machine-readable okf)"
description: "Reference for okf JSON output: the --json envelope, exit-code classes 0 to 5 and failure shapes for scripts, CI and agents that need a machine-readable CLI."
---

Scripts, CI jobs and agents consume okf through the `--json` envelope and the exit code. Both are the same on every command. Runs on this page were measured on the golden test catalogue.

## Envelope

Every command that takes `--json` prints exactly one line of JSON on stdout. The key order is fixed.

```json
{"command": "find", "ok": true, "data": {"hits": ["..."], "nearest_tags": []}, "warnings": ["lexical index absent — falling back to substring scan; run `okf build-index` for BM25 ranking"], "next": null, "error": null}
```

| Key | Content |
|---|---|
| `command` | the command as typed, verb included (`find`, `ctx show`) |
| `ok` | `true` on success |
| `data` | the result, or `null` |
| `warnings` | the notes that text mode prints on stderr as `note: ...` |
| `next` | the one next command or action; `null` when none ([guideline](/okf-cli/reference/output-guideline/)) |
| `error` | `null`, or `{"kind", "code", "message"}` |

What `data` holds:

| Command family | `data` |
|---|---|
| `find` | `{"hits": [...], "nearest_tags": [...]}`; a hit has `rank`, `title`, `type`, `path`, `description`, `snippet`, `provenance`, `tier`, `staleness` |
| `list` | array of `{title, type, path, description, tier, staleness}` |
| `index --full` | `{"bundle", "concepts": [{id, title, type, description, tier, staleness}]}` |
| `recent` | array of `{created, created_ts, title, type, path, description, tier, staleness}` |
| `read` | `{"path", "text", "tier", "staleness"}` |
| `toc` | `{"path", "title", "type", "headings": [{"level", "text"}]}` |
| `tags` | `{"tags": [{"tag", "count"}]}` |
| `check` | `{"findings": [{rule, severity, path, message, spec, profile, fix}], "summary": [{rule, severity, profile, count, fix}]}` |
| `sync-status` | `{"blocks": [...], "totals": {...}}` |
| `migrate` | `{"applied", "steps", "files", "verified", "findings", "status_mapping", "read_only"}` |

Other commands use their own shape; see the page of each command. Usage errors from the argument parser are not wrapped: they print usage on stderr and exit 2 without an envelope.

## Exit-code classes

Every command ends with exactly one class. An error without a class exits 1.

**Class 0, no `error.kind`: success**
- Returned by: every command; also `find` with a degraded arm, `wikilinks` with unresolved links, and `migrate` with findings.

**Class 1, `internal`: unexpected error, command not ported, blocked install step**
- Returned by: `install` (blocked step); panics.

**Class 2, `invalid_input`: the input is refused**
- Meaning: usage error, malformed `--where`, refused frontmatter write, `rename` without `.md` paths, `recent` outside a git repository, `--global` together with `--root`.
- `migrate` refusals: a published copy or an external bundle as target, `--apply` with a planned file that git cannot restore (uncommitted, untracked, outside a git work tree), a file the patcher refuses, an unknown `--step` name, a malformed `--actor` or `--verified` rule, a `--mount` that names no bundle directory of a catalogue, a `--mount` with a root that is a catalogue or lies inside it.
- Returned by: all commands.

**Class 3, `not_found`: catalogue root, bundle, concept, file, ctx slug or block not found**
- Returned by: navigation, search, ctx, tags, `migrate` and `sync-*` (target), move, `check` target.

**Class 4, `non_conformant`: data does not conform**
- Returned by: `check` (errors; with `--strict` also warnings); `tags --validate` with an unregistered tag; `ctx show`, `ctx read`, `ctx check`, `ctx edit` with a dead entry; `sync-insert` consumer not valid UTF-8.

**Class 5, `drift`: something is out of date**
- Returned by: `sync-status` (any block not `synced`); `sync-update` (refused or unresolvable blocks); `reindex --check` (stale or uncovered index).

**Class 120, no `error.kind`: stdout could not be written**
- Meaning: a broken pipe is no failure. Returned by any command.

Observed runs of the error classes on commands that mutate or check a catalogue (run without `--apply`, unless the row names it):

| Command | Input | Exit |
|---|---|---|
| `archive` | missing concept | 3 |
| `ctx add`, `ctx drop`, `ctx move`, `ctx remove`, `ctx rename` | unknown slug | 3 |
| `ctx create` | slug already exists | 2 |
| `migrate`, `sync-update` | target is not a directory | 3 |
| `migrate` | target is a published copy | 2 |
| `migrate --apply` | planned file has uncommitted changes | 2, nothing written |
| `migrate --mount` | root is a catalogue | 2 |
| `merge-tags`, `normalize-tags`, `remove-tags` | malformed `--where` | 2 |
| `registry convert` | file other than `TAGS.md` or `TYPES.md` | 2 (usage error) |
| `rename` | paths without `.md` | 2 |
| `sync-insert` | block not found | 3 |
| `rewrite-path` | `old` matches nothing | 0, empty `files` |

Known deviations from the help text:

- `tags --validate` and the ctx verbs `show`, `read`, `check`, `edit` exit 4 where the help says 1 [irxe] [vf2r].
- A blocked `install` plan exits 1 with a generic message [fs8c].

## Failures

A failure prints the same envelope with `ok: false`. When the failure carries a result, it stays in `data`; otherwise `data` is `null`. The exit code equals `error.code`.

Failure without data:

```text
$ okf read handbook/nope --json
{"command": "read", "ok": false, "data": null, "warnings": [], "next": null, "error": {"kind": "not_found", "code": 3, "message": "not found: handbook/nope"}}
[exit 3]
```

Failure with data (`check`, shortened):

```text
$ okf check recipes --json
{"command": "check", "ok": false, "data": {"findings": [{"rule": "kc/asset/placement", "severity": "error", "path": "recipes/shopping.txt", "message": "non-md file outside assets/", "spec": "", "profile": "local", "fix": "Move the asset into `assets/`."}, ...], "summary": [...]}, "warnings": [], "next": "okf migrate", "error": {"kind": "non_conformant", "code": 4, "message": "non_conformant"}}
[exit 4]
```

```text
$ okf tags --validate nosuchtag --json
{"command": "tags", "ok": false, "data": {"closed_vocabulary": true, "unknown": ["nosuchtag"]}, "warnings": [], "next": "okf tags --register nosuchtag \"<description>\"", "error": {"kind": "non_conformant", "code": 4, "message": "non_conformant"}}
[exit 4]

$ okf sync-status --json
{"command": "sync-status", "ok": false, "data": {"blocks": [...], "totals": {"synced": 1, "source-changed": 1, ...}}, "warnings": [], "next": "okf sync-update", "error": {"kind": "drift", "code": 5, "message": "drift"}}
[exit 5]
```

In text mode the error message goes to stderr, for example `--where: unknown operator '==' at position 6`. An unclassified error or a panic becomes `kind: internal`, exit 1; its text also goes to stderr.
