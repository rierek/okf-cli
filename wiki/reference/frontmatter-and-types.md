---
title: "Frontmatter and types: OKF fields and provenance"
description: "Frontmatter fields, path fields, the TYPES.md type vocabulary and the OKF 0.3 provenance fields generated, sources, verified and stale_after."
---

# OKF frontmatter and Open Knowledge Format types

A concept is a Markdown file that starts with a YAML block. This page lists the keys okf reads and writes, the type vocabulary, and the provenance fields (`generated`, `sources`, `verified`, `stale_after`). Terms are defined in the [Glossary](/okf-cli/reference/glossary/). The format itself is specified by the [Open Knowledge Format](https://github.com/open-knowledge-format/open-knowledge-format).

A concept as okf reads it (output of [`okf read`](/okf-cli/reference/commands/okf-read/) on the test catalogue):

```yaml title="handbook/ops/deploy.md"
---
type: Runbook
title: Deploy
description: "How to deploy: build, ship, verify"
tags:
  - ops
  - deploy
generated:
  by: human:golden
  at: 2026-01-02T10:00:00Z
verified:
  - by: human:golden
    at: 2026-01-03T10:00:00Z
sources:
  - resource: https://example.org/deploy-docs
stale_after: 2099-01-01T00:00:00Z
---
```

## Frontmatter fields

[`okf info`](/okf-cli/reference/commands/okf-info/) prints the `PROPERTIES.md` of your catalogue. The fields below are the ones `okf check` knows.

| Field | Required | Content | Check rule |
|---|---|---|---|
| `type` | yes | Registered in `TYPES.md`; without it no concept. | `okf/concept/not-concept`, `kc/type/registered` |
| `title` | no | Display title. | `okf/frontmatter/string-value` |
| `description` | no | One-line summary. | `okf/frontmatter/string-value` |
| `resource` | no | URI of the asset the concept describes. A path field. | `okf/link/path-field` |
| `tags` | no | Tags registered in `TAGS.md`, a YAML list. | `okf/frontmatter/tags-list`, `kc/tag/registered` |
| `status` | no | `draft`, `stable` or `deprecated`. Absent means `stable`. | `okf/lifecycle/status` |
| `generated` | no | `by` and `at`: who or what made the current content, and when. | `okf/trust/generated` |
| `sources` | no | List of `{resource, ...}`. | `okf/provenance/*` |
| `verified` | no | List of `{by, at}`. | `okf/trust/verified` |
| `stale_after` | no | Instant after which the concept is stale. | `okf/lifecycle/stale-after` |
| `superseded_by` | no | Path of the concept that replaces this one. A path field. | `okf/lifecycle/superseded-by` |

The key set of the table is the spec 0.3 set (§4.1, §5). Computation concepts (§10) add `computation`, `executor` and `attester`. A key that starts with `x-` is an extension key (rule `okf/frontmatter/extension-prefix`). okf keeps every key it does not know when it patches a file.

`index.md` and `log.md` are reserved files, not concepts. A `log.md` and an `index.md` below the bundle root have no frontmatter: rules `okf/reserved/index-frontmatter` and `okf/reserved/log-frontmatter`.

An actor (`by`) is `<producer>/<version>` or `<scheme>:<id>` such as `human:<id>`, `process:<id>` or `team:<id>` (rule `okf/format/actor`). An instant is an RFC 3339 date-time with an offset, or a date (rule `okf/format/timestamp`). `generated.at` and `verified[].at` are date-times, because okf compares them (rule `okf/format/date-only`).

## Path fields

A path field holds a path or a URI: `resource`, `sources[].resource`, `superseded_by`, and for a computation `computation`, `executor.resource`, `attester.resource`. The `license` of the bundle metadata can be a path too. The value resolves by three rules (§6):

- A value with a URI scheme such as `https:` is an absolute URL.
- A value that starts with `/` resolves from the bundle root: `/adr/0001.md` is `<bundle>/adr/0001.md`, wherever the file sits.
- Any other value resolves from the directory of the file that holds it: `../other.md`.

A value that resolves outside the bundle is external, and okf does not read it from the file system. `/x` never means the catalogue root: to name a file of another bundle, write a relative path. Rule `okf/link/path-field` reports a path field that names no file of the bundle.

In a bundle that declares `okf_version` 0.2 or nothing, a value without a leading `/` that does not resolve from its file is also tried from the bundle root (rule `okf/link/path-field-fallback`). [`okf migrate`](/okf-cli/reference/commands/okf-migrate/) step `paths` rewrites these values to the 0.3 forms.

## Bundle metadata

The bundle-root `index.md` carries the metadata of the bundle (§8.1): `okf_version` (a quoted string, `"0.3"`), `title`, `description` (one sentence: when to use the bundle) and `license`. A producer that regenerates `index.md` keeps this frontmatter. Rule `okf/bundle/root-index` warns when it is missing, and `okf/bundle/version` reports the declared version.

## Types

`TYPES.md` in the catalogue root is the type vocabulary: a table `| Type | Meaning |`. The test catalogue registers:

| Type | Meaning |
|---|---|
| `Concept` | An explained idea |
| `Context` | A curated reading list |
| `Guide` | Step-by-step instructions |
| `Runbook` | Operational procedure |
| `Rule` | A binding statement |
| `Recipe` | Food preparation |
| `Note` | Loose observation |

[`okf check`](/okf-cli/reference/commands/okf-check/) reports a concept whose `type` is missing from this table (`kc/type/registered`). Set `types_source` in [`.okf.toml`](/okf-cli/reference/configuration/#okftoml), or pass `okf check --types`, to read the table from another file. `okf registry convert TYPES.md --to block` switches the file between table and block form.

## Provenance

Provenance fields say where a concept came from and how far to trust it.

- `generated`: `by` (required, non-empty) and `at`. `at` is the time of the last meaningful change of the content: a format, whitespace or link repair does not move it. Rule `okf/trust/generated` demands a `by`.
- `sources`: a list of entries, each with a `resource`. `sources.last_modified` and `sources.usage_window.from` / `.to` are timestamp keys you can filter on with [`--where`](/okf-cli/reference/where-filter/).
- `verified`: a list of `{by, at}`. [`okf verify`](/okf-cli/reference/commands/okf-verify/) writes an entry.
- `stale_after`: an instant. A concept is **stale** once that instant has passed.
- `timestamp` is the pre-0.3 key that `generated` replaces. A consumer reads it only when `generated` is absent.

okf derives a **trust tier** from `verified` only:

| Tier | Meaning |
|---|---|
| `unverified` | No current event. |
| `human-reviewed` | At least one current event has a `human:<id>` actor. |
| `machine-confirmed` | Any other current event. |

An event is current when it has a valid `by` and a parseable `at`, and `at` is not before `generated.at` (without a parseable `generated.at`, every such event is current).

`--json` output of `list`, `find`, `read` and `recent` shows the tier as `tier` and the stale state as `staleness` (`fresh`, `stale` or `malformed`).

A bundle that declares version 0.2 or no version stays readable: `okf check` applies the 0.2 fallbacks to it. [`okf migrate`](/okf-cli/reference/commands/okf-migrate/) moves a catalogue or a source repository to 0.3. See [Migrate to OKF 0.3](/okf-cli/use-cases/migrate-to-okf-0-3/).

## Editing rules

Commands that change frontmatter (`merge-tags`, `normalize-tags`, `remove-tags`) patch it line by line, so the existing formatting is kept.

It refuses shapes it cannot edit safely:

- a lone CR line ending;
- a flow-mapping root;
- anchors or aliases on the edited value;
- a comment inside a multi-line flow list;
- some list layouts.

A refused file ends the whole run with exit 2 and the message `<path>: <reason>`. okf writes nothing, also in a dry run. Fix the file by hand, then run again.

:::note
`okf check` reports a block that does not parse or is not closed as `okf/frontmatter/parseable`, and a repeated key as `okf/frontmatter/duplicate-key`.
:::

Read next: [Conformance checks](/okf-cli/features/conformance-checks/), [Safe edits](/okf-cli/features/safe-edits/).
