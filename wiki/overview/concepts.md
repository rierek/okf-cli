---
title: "OKF concepts: catalogue, bundle, concept and frontmatter"
description: "How an Open Knowledge Format catalogue is built: catalogue, bundle, concept, type, frontmatter, okf_version and the provenance fields okf checks."
---

## OKF concepts: catalogue, bundle, concept and frontmatter

**After this page you can tell a catalogue from a bundle from a concept, and you know which frontmatter fields okf reads.**

Terms are defined once in the [glossary](/okf-cli/reference/glossary/). Examples come from the test catalogue of the okf repository, run with okf 0.3.

## Catalogue, bundle, concept

```mermaid
flowchart TD
  C["Catalogue (root directory)"] --> B1["Bundle: handbook"]
  C --> B2["Bundle: recipes"]
  C --> B3["Bundle: _ctx"]
  C --> F["TYPES.md, PROPERTIES.md, TAGS.md, .okf.toml"]
  B1 --> K1["Concept: ops/deploy"]
  B1 --> K2["Concept: glossary"]
```

- A **catalogue** is a directory that holds several bundles: the root. okf finds it by `.okf.toml`, or by `SPEC.md` together with `TYPES.md`.
- A **bundle** is an immediate subdirectory of the root. Names that start with `.` or `_` are not bundles. `_ctx/` is the one exception: it holds the [context bundles](/okf-cli/features/context-bundles/). `_archive/` holds archived concepts and stays hidden from search and list unless you name it.
- A **concept** is a `.md` file in a bundle with YAML frontmatter and a `type`. Its concept-id is its path below the bundle, without `.md`. The `path` in okf output is `<bundle>/<concept-id>`.

okf decides what the root is by three steps, in this order:

1. The root holds a catalogue marker (`.okf.toml`, or `SPEC.md` with `TYPES.md`): it is a catalogue, and its subdirectories are the bundles. One exception, applied only by `check --mount` and `migrate --mount`: a root whose `index.md` has frontmatter and whose `.okf.toml` holds only a glossary `[register]` table (no `copies`, no `SPEC.md` or `TYPES.md`) is one bundle, not a catalogue.
2. No marker, but the `index.md` at the root has frontmatter: the root is one bundle (a single bundle, for example a clone of one repository).
3. Neither: okf takes the root as one bundle.

```text title="A catalogue on disk"
catalogue/
├── .okf.toml
├── SPEC.md
├── TYPES.md
├── PROPERTIES.md
├── TAGS.md
├── handbook/
│   ├── index.md
│   ├── glossary.md
│   └── ops/
│       └── deploy.md
├── recipes/
└── _ctx/
    └── onboarding.md
```

`handbook/ops/deploy.md` is the concept with bundle `handbook`, concept-id `ops/deploy` and path `handbook/ops/deploy`.

Two file names are reserved and are never concepts: `index.md` and `log.md`. Any other `.md` file is a concept when it has frontmatter with a `type` that is not empty. A `README.md` or `AGENTS.md` without a `type` is not a concept: okf skips it, and `okf check` warns about it. Inside a catalogue (the local profile) the warning is not given for a `README.md` or an `index-map.md`, which are documents of the catalogue. A file whose name does not end in `.md` is an asset; assets may be linked and do not count as concepts. Files and directories that start with `.` are not part of a bundle, and okf does not follow a symbolic link that leaves the bundle.

## The specification

:::note[okf follows the specification]
okf-cli implements the [Open Knowledge Format specification](https://github.com/open-knowledge-format/open-knowledge-format), version 0.3. It follows the specification and is adapted when it changes.
:::

The `okf_version` key in the `index.md` at the root of a bundle names the version of that bundle. A bundle that declares `okf_version: "0.3"` is read by the rules of 0.3. A bundle that declares 0.2 or earlier, or declares nothing, is read with the fallbacks of §12.1 and one more of okf:

- a path field without a leading `/` that does not resolve from its own file is tried from the bundle root (§6.2);
- `/<bundle>/<concept>.md` links, the form that older okf versions wrote, are still read (this is an addition of okf, §12.1 does not list it);
- the older field `timestamp` and a `# Citations` section are still understood (Appendix B of the specification).

`okf check` prints `okf/bundle/version` for such a bundle. `okf migrate` converts the fields and files it can; its last step, `version`, sets `okf_version: "0.3"` in the root `index.md` when the bundle then needs no 0.2 fallback and holds no ambiguous link, and otherwise reports `version-blocked` with the blocking findings. Use `okf migrate --step <name>` to run one step; see [migrate a catalogue](/okf-cli/use-cases/migrate-to-okf-0-3/). [okf.md](https://okf.md/) is a community guide.

## Links

Links in the body and path fields in the frontmatter (`resource`, `sources[].resource`, `superseded_by`) follow one rule (§6):

1. A value with a URI scheme, for example `https:`, is an absolute URL.
2. A value that starts with `/` is read from the root of its bundle: `/ops/deploy.md`.
3. Any other value is read from the directory of the file that holds it: `../getting-started.md`.

Both in-bundle forms are valid. A value that leaves the bundle is external to that bundle. Inside a catalogue okf reads the other bundles of the catalogue; for a bundle on its own it never reads such a value from the disk. A link to a concept that does not exist is allowed: it can be knowledge that nobody has written yet. `[[wikilinks]]` are not links in OKF.

## Types and frontmatter

Every concept starts with a YAML frontmatter block. `type` is the one required field. The catalogue lists the valid types in `TYPES.md` and the properties in `PROPERTIES.md`. `okf info` prints both.

```text title="handbook/ops/incident-2026.md"
---
type: Note
title: "Incident 2026"
description: A past incident
tags:
  - incident
stale_after: 2026-01-05T00:00:00Z
---

# Incident 2026

## Timeline

Short timeline.
```

| Field | Meaning |
|---|---|
| `type` | Required, not empty, registered in `TYPES.md`. |
| `title`, `description` | Display title and one-line summary. |
| `tags` | Tags registered in `TAGS.md`, in block-list form. |
| `status` | `draft`, `stable` or `deprecated`. No `status` means stable; any other value is not current. |
| `generated` | Provenance of the content: `by`, `at`. `by` must not be empty. Replaces `timestamp`. |
| `sources` | List of sources, each with a `resource`. |
| `verified` | List of review entries `{by, at}`. `okf verify` writes them. |
| `stale_after` | Instant after which the concept counts as stale: a date-time with an offset or a date. |
| `superseded_by` | Path to the concept that replaces this one. It has a meaning with `status: deprecated`. |

The full field list with the check rule of each field is in [Frontmatter and types](/okf-cli/reference/frontmatter-and-types/).

## Provenance, trust and freshness

OKF 0.3 (§5) defines these families of frontmatter. All are optional, and okf never rejects a concept that lacks them.

- `generated` records who made the content and when: `generated: {by, at}`. It replaces the field `timestamp` of older bundles. `okf migrate --step timestamp` makes that change under the actor you name with `--actor`; see [migrate a catalogue](/okf-cli/use-cases/migrate-to-okf-0-3/).
- `sources` lists the materials a concept comes from, each with a `resource`.
- `verified` lists reviews. `okf verify` records one. The reviewer is `<producer>/<version>` or `<scheme>:<id>`, for example `human:<id>`, `process:<id>` or `team:<id>`.
- `stale_after` is the instant after which the concept counts as stale.
- `status` (`draft`, `stable`, `deprecated`) and `superseded_by` give the lifecycle.

Every timestamp key (`generated.at`, `verified[].at`, `stale_after`, `sources[].last_modified`, `usage_window.from`, `usage_window.to`) takes one of two forms: a date-time with an offset or `Z` (`2026-06-30T14:00:00Z`), or a date (`2026-06-30`, the start of that day in UTC). Any other value is not a timestamp.

- `okf check` reports problems. A `stale_after` in the past is information: `okf/lifecycle/stale-after`. A `generated` without `by` is a warning: `okf/trust/generated`.
- The trust tier follows from the current `verified` events: an event counts when it has a valid `by` and a parseable `at` that is not before `generated.at`. `unverified` (no such event), `human-reviewed` (at least one counted `human:<id>`), otherwise `machine-confirmed`. The `--json` output of `list`, `find`, `read`, `recent` and `index --full` shows `tier` and `staleness` (`fresh`, `stale` or `malformed`).
- The staleness comes from `stale_after` alone: `stale` once the instant has passed, `fresh` while it has not or when the key is absent, `malformed` when the value is no timestamp. A malformed value is never fresh. `--where "staleness = stale"` selects by it.

Bundles that declare `okf_version: "0.3"` get exactly these rules. A bundle that declares 0.2 or earlier, or nothing, is read with the fallbacks of the specification (§12.1); see [The specification](#the-specification).

## Context bundles, tags, canon blocks

- **Context bundle.** A file `_ctx/<slug>.md` with `type: Context`. It lists concepts in reading order, each one *required* or *reference*. See [Context bundles](/okf-cli/features/context-bundles/).
- **Tags.** `TAGS.md` is the tag registry. `okf check` warns about a tag that is not registered. See [Tags and registry](/okf-cli/features/tags-and-registry/).
- **Canon block.** A marked block in a concept that mirrors text owned by one other concept. `okf sync-*` keeps the copies equal. See [Canon blocks](/okf-cli/features/canon-blocks/).

## Search and index artefacts

okf writes two optional caches inside the catalogue:

- `.fts/fts.sqlite`: the lexical (BM25) index. `okf build-index` writes it. It holds title, aliases, directory, headings, description, tags and body of each concept.
- `.tagvec/tag_vectors.sqlite`: tag and concept embeddings for the semantic arm. `okf build-semantic-index` writes it. Embeddings come from the endpoint in `[embedding]` of the user config (default: Voyage `voyage-3-large`); see [Configuration](/okf-cli/reference/configuration/).

Neither file is part of your content. In a git repository both show as untracked. See [Search](/okf-cli/features/search/).

## Reference

- [Glossary](/okf-cli/reference/glossary/)
- [Frontmatter and types](/okf-cli/reference/frontmatter-and-types/)
- [First steps](/okf-cli/overview/first-steps/): run the commands on a test catalogue
