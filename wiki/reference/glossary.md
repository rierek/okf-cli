---
title: "Glossary: catalogue, bundle, concept and other okf terms"
description: "Definitions of the okf terms: catalogue, bundle, concept, type, frontmatter, ctx bundle, canon block, registry, envelope, root, FTS index, semantic arm, dry run and apply."
---

# OKF glossary: catalogue, bundle, concept

Every other page of this documentation uses these terms in exactly this meaning. For the file format itself see [Frontmatter and types](/okf-cli/reference/frontmatter-and-types/). For the settings that select a catalogue see [Configuration](/okf-cli/reference/configuration/).

## Terms

### Catalogue

A directory that holds knowledge as Markdown files. It is the *root* that okf works on. A directory counts as a catalogue when it contains `.okf.toml`, or `SPEC.md` together with `TYPES.md`. The catalogue-level files are `TYPES.md`, `PROPERTIES.md`, `TAGS.md`, `SPEC.md` and `.okf.toml`.

### Bundle

An immediate subdirectory of the catalogue whose name does not start with `.` or `_`. `_ctx/` is the one `_` directory that counts as a bundle (it holds the ctx bundles). `_archive/` holds archived concepts as `_archive/<bundle>/...`; search and list hide it unless you name `archived`. Not to be confused with a *ctx bundle*.

### Concept

A `.md` file in a bundle that has YAML frontmatter. Its *concept-id* is its path below the bundle without `.md`. The file `handbook/ops/deploy.md` is the concept `ops/deploy` in the bundle `handbook`. Output shows `path` as `<bundle>/<concept-id>`. The files `index.md`, `log.md`, `readme.md` and `index-map.md` are reserved: they are not concepts and never carry `type`.

### Type

The `type` frontmatter value of a concept, for example `Rule` or `Guide`. A type must be registered in `TYPES.md`. See [Types](/okf-cli/reference/frontmatter-and-types/#types).

### Frontmatter

The YAML block at the top of a concept, between two `---` lines. It carries `type`, `title`, `description`, `tags` and the provenance fields. See [Frontmatter fields](/okf-cli/reference/frontmatter-and-types/#frontmatter-fields).

ctx bundle
:   A curated reading list in `_ctx/<slug>.md`: a table of entries in reading order. Each entry has a position and a mode, `pflicht` (read first) or `nachschlag` (look up when needed). Titles and types of the entries are read live from the concept files. Commands: [`okf ctx`](/okf-cli/reference/commands/okf-ctx/). See [Context bundles](/okf-cli/features/context-bundles/).

### Canon block

Text with exactly one owner. The owner concept declares it between `<!-- okf:canon id=<block-id> -->` and `<!-- /okf:canon -->`. A consumer concept holds a *sync block*, a managed copy of the payload that carries `source=` and a hash. Do not edit a sync block by hand. Commands: `sync-export`, `sync-insert`, `sync-status`, `sync-update`. See [Canon blocks](/okf-cli/features/canon-blocks/).

### Registry

A closed vocabulary kept in a catalogue file. `TAGS.md` is the tag registry, `TYPES.md` is the type registry. Both are tables (`| Tag | Description |`, `| Type | Meaning |`), or block form. [`okf registry convert`](/okf-cli/reference/commands/okf-registry-convert/) switches between the two forms. See [Tags and the registry](/okf-cli/features/tags-and-registry/).

### Envelope

The JSON object that every command prints with `--json`: `{command, ok, data, warnings, next, error}`. See [JSON output and exit codes](/okf-cli/reference/json-output-and-exit-codes/).

### Root

The catalogue directory a command works on. okf resolves it from `--root`, from the nearest catalogue or declared bundle (root `index.md` with `okf_version`) above the working directory, or from the user config. See [Root resolution order](/okf-cli/reference/configuration/#root-resolution-order).

### FTS index

The lexical search index `.fts/fts.sqlite` (SQLite FTS5, ranked with bm25: title and aliases weigh 10, directory 7, headings 5, description and tags 3, body 1). [`okf build-index`](/okf-cli/reference/commands/okf-build-index/) writes it.

### Semantic arm

The embedding-based half of search. It uses vectors in `.tagvec/tag_vectors.sqlite`, written by [`okf build-semantic-index`](/okf-cli/reference/commands/okf-build-semantic-index/). The embedding endpoint and model come from `[embedding]` in the user config; the default is Voyage `voyage-3-large`. See [Search](/okf-cli/features/search/).

### Dry run

The default of most commands that change files, for example `install`, `migrate`, `merge-tags` and `sync-update`. okf prints what it would change, in lines that start with `would`, and writes nothing. It ends with a `Next:` line that repeats the command with `--apply`. Not every changing command has a dry run: `tags --register` writes at once.

### Apply

Running a command with `--apply` so that okf writes the change. The flag list on each command page states whether a command has it.
