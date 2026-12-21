---
title: "Migrate to OKF 0.3"
description: "Migrate a catalogue or a single bundle to OKF 0.3 with okf migrate: actor rules, --mount for a source repository, dry run first, second run plans 0 changes."
---

# Migrate to OKF 0.3: `okf migrate`

**`okf migrate` brings bundles from OKF 0.2 to 0.3 in named steps, and it shows every change before it writes one.** It turns `timestamp` into `generated`, maps old `status` values, rewrites path fields and `/` links to the 0.3 forms, and declares `okf_version: "0.3"` in a bundle that no longer needs a 0.2 fallback. The output below comes from a throwaway catalogue.

## Set it up

1. Put the catalogue under git and commit. The migration then lands as one reviewable diff. `--apply` refuses a file that git cannot restore.
2. Decide who made the content. `migrate` never reads git history and never guesses an author. The actor of `generated.by` is always a parameter: the step `timestamp` writes `generated: {by, at}` only for files that an `--actor` rule names.

   ```text
   --actor '*@topics=process:working-topics' --actor '*@archive=human:erik' --actor '*=human:erik'
   ```

   A selector is `*` or a type, each optionally with `@topics` (files under a topic root: `topics/` directly under the bundle root with a `topics.md` of type `TopicIndex`, or `TopicAnchor`, its former name) or `@archive` (files below `<bundle>/_archive/`). The most specific selector wins, in this order: `<Type>@archive`, `*@archive`, `<Type>@topics`, `<Type>`, `*@topics`, `*`. A file with `timestamp` that no rule names stays as it is and is a finding of kind `no-actor-rule`. A file without `type` is named by no rule, not even `*`.
3. Decide who confirmed the content. `migrate` writes a `verified` event only for a rule you give. `--verified '*=human:erik'` appends `{by: human:erik, at: <timestamp>}` to `verified` for the files whose most specific selector (of `--actor` and `--verified`) is named by a `--verified` rule. A more specific `--actor` selector without a `--verified` rule means no event, with no fallback. A `human:` actor confirms every selected file as human-reviewed. The preview lists each one as `verified <path>`: read that list before `--apply`.

`at` is the text of the old `timestamp` (a date gets `T00:00:00Z`). An existing `generated` is never overwritten: the file loses only `timestamp`. `migrate` never lowers a trust tier. When the new `generated.at` would make the existing `verified` events not current, the file stays as it is and the finding is `tier-drop`. A `timestamp` after the current time is refused (`timestamp-in-future`).

## Migrate a catalogue

Run `okf migrate` without `--apply`. It is a dry run and exits 0:

```text title="Dry run (shortened)"
$ okf --root <catalogue> migrate recipes --actor '*=human:erik' --verified '*=human:erik'
status mapping:
  active -> stable (1 file)
  obsolete -> deprecated (1 file)
  todo -> draft (1 file)
Step       Files  Changes
status     3      status values to their spec 0.3 decision
sources    1      citation sections of the body into `sources`
links      5      links to the spec 0.3 form
paths      0      path fields to the form of spec 0.3
reserved   0      frontmatter off index.md of subdirectories and log.md
tags       0      comma-separated `tags` into a list
timestamp  2      `timestamp` into `generated: {by, at}`
version    1      `okf_version` of the bundle to 0.3
--- a/recipes/bread.md
+++ b/recipes/bread.md
@@ -5,8 +5,13 @@
 tags:
   - food
   - bread
-timestamp: 2025-12-02T08:00:00Z
-status: todo
+generated:
+  by: human:erik
+  at: '2025-12-02T08:00:00Z'
+status: draft
+verified:
+  - by: human:erik
+    at: '2025-12-02T08:00:00Z'
 ---
 
 # Bread
…
verified recipes/bread.md: by human:erik at 2025-12-02T08:00:00Z
verified recipes/pasta.md: by human:erik at 2025-12-01T08:00:00Z
finding recipes/salad.md [paths/not-a-bundle-path]: superseded_by "recipes/soup" names no file of the bundle or the catalogue
finding recipes/stew.md [paths/not-a-bundle-path]: superseded_by "handbook/ops/deploy" names no file of the bundle or the catalogue
migrate: would migrate 7 files, 2 findings
Next: okf --root <catalogue> migrate recipes --actor '*=human:erik' --verified '*=human:erik' --apply
```

Without a target the run covers every own bundle of the catalogue. `recipes` narrows it to one bundle, `recipes/<subdir>` to a part of it.

Then:

1. Read the status mapping and the `finding` lines. A finding names the file, the step and the kind. A status value without a recorded decision stays and is a finding of kind `no-decision`; edit that file by hand to `draft`, `stable` or `deprecated`.
2. Write the changes with `--apply`, then review `git diff`.
3. Run `okf check`. The rules `okf/trust/generated`, `okf/lifecycle/status` and `okf/link/path-field` report what is still wrong.
4. Commit. Run the same `okf migrate` again: the second run plans 0 files. The two findings stay: they name a field that only you can fix.

```text title="Second run after the commit"
$ okf --root <catalogue> migrate recipes --actor '*=human:erik' --verified '*=human:erik'
status mapping:
  deprecated -> deprecated (1 file)
  draft -> draft (1 file)
  stable -> stable (1 file)
Step       Files  Changes
status     0      status values to their spec 0.3 decision
sources    0      citation sections of the body into `sources`
links      0      links to the spec 0.3 form
paths      0      path fields to the form of spec 0.3
reserved   0      frontmatter off index.md of subdirectories and log.md
tags       0      comma-separated `tags` into a list
timestamp  0      `timestamp` into `generated: {by, at}`
version    0      `okf_version` of the bundle to 0.3
finding recipes/salad.md [paths/not-a-bundle-path]: superseded_by "recipes/soup" names no file of the bundle or the catalogue
finding recipes/stew.md [paths/not-a-bundle-path]: superseded_by "handbook/ops/deploy" names no file of the bundle or the catalogue
migrate: would migrate 0 files, 2 findings
```

## Migrate a source repository with `--mount`

A catalogue can hold a published copy of a bundle that lives in another repository (a source repository, `[published]` in `.okf.toml`). `migrate` never writes into the copy: the change belongs at the source. Run `migrate` at the source and name the place of its copy with `--mount`:

```text title="Run in the source repository"
$ okf --root <source>/okf migrate --mount <catalogue>/recipes \
    --actor '*=human:erik' --verified '*=human:erik' --apply
```

`--root` is the single bundle (here `<source>/okf`). `--mount` names the bundle directory of the catalogue that stands in the place of this bundle. The bundle takes its own name, its sibling bundles and the catalogue config from there, so links to other bundles resolve as they do in the catalogue. Only files under `--root` are written. `--mount` needs a root that is a single bundle outside the catalogue, and `<catalogue>/recipes` must be a bundle directory of a catalogue. A hull bundle whose `.okf.toml` holds only a glossary `[register]` table counts as a single bundle; a root with `register.copies`, `SPEC.md` or `TYPES.md` is a catalogue and is refused.

The result of the run at the source equals the result of the catalogue run: the files are byte for byte the same. Commit it in the source repository, publish the bundle to the catalogue as usual, then run `okf check --mount <catalogue>/recipes` at the source.

## What migrate refuses

- **Published copy or external bundle as target.** Exit 2 `refusing to write into recipes: published copy of /tmp/src; make the change at the source, /tmp/src`. A run without a target skips such a bundle and reports `read-only      recipes  (published copy of /tmp/src — 3 file(s) skipped)`.
- **Files that git cannot restore.** `--apply` refuses when a file of the plan has uncommitted changes, is untracked, or lies outside a git work tree. Exit 2, nothing is written:

  ```text
  migrate --apply refused: 1 file(s) of the plan are not restorable with git; nothing was written:
    recipes/soup.md (dirty)
  Commit or stash these files, then run migrate again.
  ```

  A dry run lists them as findings of step `git` (kinds `dirty`, `untracked`, `no-repository`) and exits 0. A file that git ignores is left out of the plan (kind `ignored`).
- **A file the patcher cannot edit.** The whole run ends with exit 2 and `<path>: <reason>`. Nothing is written, also in a dry run. Fix the file by hand and run again. See [known limitations](/okf-cli/known-limitations/).
- **A file with unreadable frontmatter or not valid UTF-8.** The file stays unchanged and the finding is `frontmatter/unreadable-frontmatter` (the closing `---` is missing, or the block does not parse) or `frontmatter/not-utf-8`. The run exits 0.
- **The version bump of a bundle with such a file.** `okf_version` stays `"0.2"` and the finding `version/version-blocked` names every blocker: an unreadable or non-UTF-8 file, a link or path that only a 0.2 fallback resolves and that this run does not rewrite (for example `--step version` alone), an `ambiguous` link, or a root `index.md` without readable frontmatter. Fix the blockers and run again: the bump comes with the next run.

```text title="A bundle whose version stays"
finding handbook/broken.md [frontmatter/unreadable-frontmatter]: the closing `---` line is missing; the file is left unchanged
finding handbook/index.md [version/version-blocked]: handbook keeps okf_version "0.2": handbook/broken.md: unreadable frontmatter, links not migrated
```

## The steps

`migrate` runs named steps in a fixed order: `status`, `sources`, `links`, `paths`, `reserved`, `tags`, `timestamp`, `version`. `--step <name>` (repeatable) plans only the named steps, still in that order. An unknown name exits 2 and lists the known ones. Each file is one change, whatever the number of steps.

**`status`**
- Effect: maps old values to `draft`, `stable` or `deprecated`.

**`sources`**
- Effect: brings citation sections to the `sources` field. A section with a table, or a block without a resource, stays (finding `not-mechanical`).

**`links`**
- Effect: a `/` link in a body that does not resolve from the bundle root names the catalogue. It becomes the relative link to that location.
- Findings: `dangling` (the target is missing, the link is rewritten), `unresolvable` (kept), `ambiguous` (it resolves from the bundle root, and its first segment is also a bundle: kept).

**`paths`**
- Effect: brings path fields (`resource`, `superseded_by`, `sources[].resource` and the others of spec §6.2) to the 0.3 form. `/<own-bundle>/x.md` becomes `/x.md`, a value that names a file of another bundle becomes a relative path, a bare value that only the 0.2 fallback finds from the bundle root gets a leading `/`.
- Finding: `not-a-bundle-path` for a value that names no file (a host path, a path from outside the bundle, prose). The value stays.

**`reserved`**
- Effect: removes the frontmatter of a subdirectory `index.md` or a `log.md` when it is empty or holds only `okf_version`. The body stays byte for byte. The `index.md` at the root of a bundle is never touched.
- Findings: `reserved-frontmatter` (other keys: the frontmatter stays), `reserved-conflict` (another step edits the same file: run `--step reserved` alone).

**`tags`**
- Effect: writes a scalar `tags` value with commas as a flow list (`tags: a, b` becomes `tags: [a, b]`).

**`timestamp`**
- Effect: `timestamp` becomes `generated` by the rules of [Set it up](#set-it-up), plus `verified` events for `--verified` rules.

**`version`**
- Effect: sets `okf_version: "0.3"` in the root `index.md` of a bundle that needs no 0.2 fallback and holds no `ambiguous` link. A bundle that declares 0.3 or later plans nothing. A run that does not cover a whole bundle plans nothing for it and reports `version-skipped`.

The run covers every `.md` file of your own bundles, reserved files and `assets/` included. The catalogue-level `_archive/` and `_inbox/` are outside the run.

For scripts, `--json` prints the envelope with `data` = `{applied, steps, files, verified, findings, status_mapping, read_only}`. `steps` holds `{step, files}` for each step that ran, `findings` holds `{path, step, kind, detail}`.

## Who sets `generated` after the migration

`generated.at` is the time of the last meaningful change of the content (spec §5.2). A format, whitespace or link repair does not move it.

A writer that changes the meaning of a concept sets `generated` with its own actor and the current time. This is the honesty rule: the actor in `generated.by` is the one that made the current content. A person who rewrites a paragraph sets `human:<id>`, an agent sets its own `<producer>/<version>` or `process:<id>`.

The writers of okf-cli (`migrate`, `rename`, `reindex`, the tag verbs and the others) change form, never meaning. They leave `generated` alone. `migrate` converts an old `timestamp` into `generated` only under the actor that you name. `okf check` reports `kc/trust/drift` when a body changed without a new `generated.at`.

## What you get

Files that carry `generated` (`by`, `at`) in place of `timestamp`, `status` values from the set `draft`, `stable`, `deprecated`, path fields and links in the 0.3 forms, and `okf_version: "0.3"` in each bundle that could take it. A file you fixed by hand after a `finding` line passes the same rules.

## Limits

- `migrate` exits 0 on success, 2 for a refusal listed above and 3 for a target that is not a directory.
- `okf check` can report findings unrelated to the migration. Read the rule names.
- A file that keeps `timestamp` after the run has a finding of step `timestamp` (`no-actor-rule`, `tier-drop`, `timestamp-in-future`, `not-mechanical`).

## Reference

- [`okf migrate`](/okf-cli/reference/commands/okf-migrate/)
- [`okf check`](/okf-cli/reference/commands/okf-check/)
- [Frontmatter and types](/okf-cli/reference/frontmatter-and-types/)
- [Troubleshooting](/okf-cli/overview/troubleshooting/)
