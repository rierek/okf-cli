# Migrate a bundle to OKF 0.3

Goal: every concept of `<bundle>` uses the OKF 0.3 forms: `generated` instead of `timestamp`, `sources` instead of a `# Citations` list, links that resolve from the file (`../<bundle>/…` across bundles), path fields written from the bundle root as `/x`, no frontmatter in subdirectory `index.md` and `log.md`, and `okf_version: "0.3"` in the bundle-root `index.md`. `okf migrate` does the mechanical part. You decide actors and fix the findings it cannot decide.

Normative source: OKF 0.3, https://okf.md/spec/, sections 5 (provenance and trust), 6 (links and path fields), 8.1 (`okf_version`), 12.1 (bundles from earlier versions) and 13 (changes from 0.2). Field rules (shapes, actors, time format) and the honesty rule for `generated`: write-concepts.md, section 4; load it together with this file.

Needs git: `command -v git`.

## Contents

- Checklist
- What 0.3 changes
- What `okf migrate` does
- Actors and `verified`
- Procedure: phases 0 to 5
- Keys that migrate does not touch
- Failure modes

## Checklist

Copy into your task list (todo tool or scratch list), tick one by one. Each phase ends at a review point: show the user `git diff --stat`, and commit only when the user asked for commits.

- [ ] Phase 0: baseline -> done when the tree is clean, `check` output is saved and the first dry-run is read -> on failure: commit or stash the user's changes first
- [ ] Phase 1: rules -> done when the user named the actor for every file group (and, only if the user said so, the `verified` rule) -> on failure: ask; never invent an actor
- [ ] Phase 2: apply -> done when `migrate --apply` ended with exit 0 and you reviewed `git diff` -> on failure: read the error, fix the cause, rerun the dry-run
- [ ] Phase 3: findings -> done when every finding is fixed by hand or named in your report -> on failure: fix the file, rerun the dry-run
- [ ] Phase 4: repeat -> done when the dry-run ends `would migrate 0 files` -> on failure: back to phase 3
- [ ] Phase 5: verify -> done when every criterion in phase 5 holds -> on failure: back to the phase that owns the finding, rerun phase 5 until clean

## What 0.3 changes

- A value in a path field without a leading `/` resolves from the directory of its file. In 0.2 it resolved from the bundle root. The `/x` form always means the bundle root.
- A link target resolves like a path field: `/x` from the bundle root, any other value from the directory of its file. Both forms are valid. okf writes and keeps the relative form inside a bundle and `../<bundle>/…` across bundles. A `/<bundle>/…` link of a 0.2 bundle held only from the catalogue root: `migrate` rewrites it.
- `index.md` of a subdirectory and `log.md` carry no frontmatter. Only the bundle-root `index.md` has frontmatter, and it holds `okf_version`.
- `generated: { by, at }` replaces `timestamp`. `status` values are `draft`, `stable` or `deprecated`.
- Unchanged: required non-empty `type`, `title`, `description`, `tags`, markdown links, extra keys.

## What `okf migrate` does

`okf --root <catalogue> migrate [<bundle>|<bundle>/<subdir>] [--step NAME] [--actor RULE] [--verified RULE] [--mount PATH] [--apply] [--json]`. Without `--apply` it only previews (exit 0): a status mapping, a count per step, the diff of every changed file, one line per finding and the summary `migrate: would migrate N files, M findings`, then `Next:` with the same command plus `--apply`. No target means the whole catalogue. A second run after `--apply` plans nothing.

The steps run in this order; `--step NAME` (repeatable) runs only the named ones, still in this order.

**Steps**

- `status`: sets `status` to `draft`, `stable` or `deprecated` by a fixed mapping (`active`, `accepted` to `stable`; `todo`, `planned` to `draft`; `obsolete`, `archived` to `deprecated`). A value with no mapping is a finding `status/no-decision`.
- `sources`: moves a `# Citations` section of the body into `sources`. A concept that already has `sources` is a finding `sources/has-sources`; a section it cannot convert is `sources/not-mechanical`.
- `links`: rewrites `/<bundle>/…` body links to relative links, `../<bundle>/…` across bundles. A link that resolves from the bundle root stays. Findings: `ambiguous` (resolves from the bundle root, and its first segment is also a bundle: kept), `unresolvable` (resolves nowhere: kept), `dangling` (the target does not exist: rewritten anyway).
- `paths`: writes a path field that names a file of its own bundle as `/<path from the bundle root>`, and one that names a file of another bundle relative to the file. A URL stays. A value that names no file is a finding `paths/not-a-bundle-path` and stays.
- `reserved`: removes empty frontmatter, or frontmatter that holds only `okf_version`, from subdirectory `index.md` and `log.md`. Other keys stay: finding `reserved/reserved-frontmatter`. The bundle-root `index.md` is never touched.
- `tags`: a scalar `tags` value with commas becomes a list.
- `timestamp`: replaces `timestamp` by `generated: { by, at }` with the actor from `--actor`. Findings: `no-actor-rule` (no rule names the file: it keeps `timestamp`) and `tier-drop` (the edit would lower the trust tier: file unchanged).
- `version`: sets `okf_version: "0.3"` in the bundle-root `index.md` when the bundle needs no 0.2 fallback and has no `ambiguous` link. Else the declared version stays and `version/version-blocked` names each blocker.

A file with unreadable frontmatter stays unchanged: finding `frontmatter/unreadable-frontmatter`. A bundle that is read-only (external, or a published copy) is skipped or refused: migrate its source bundle instead, in the repository that owns it, with `--mount <catalogue>/<bundle>` (the root is then the bundle itself; only files under `--root` are written). `--as-of <instant>` before the command fixes the current time.

## Actors and `verified`

`--actor '<selector>[,<selector>…]=<actor>'` (repeatable) names `generated.by` for the files `timestamp` converts. A selector is `*` or a type name, optionally with `@topics` or `@archive`. The most specific rule wins: `<Type>@archive`, `*@archive`, `<Type>@topics`, `<Type>`, `*@topics`, `*`.

- The user names the actors. `human:<id>` only for a person the user names as the author of the current text; `process:<id>` for an automated job. Never write an actor you were not told, and never your own actor for text you did not write.
- An old `author` key does not prove authorship: keep it as an extra key until the user confirms the person.
- `--verified '<selector>=<actor>'` also appends `{ by, at }` to `verified`. Use it only when the user states that a person reviewed these files. Migration is not a review; without that statement leave `verified` out. Unverified is an honest state.
- After migration the honesty rule applies (write-concepts.md, section 4): an agent that changes the content of a concept sets `generated` to its own actor and the current UTC time; trivial edits and the okf writers leave it alone.

## Procedure: phases 0 to 5

Work in the repository that holds the bundle: `git -C <catalogue>/<bundle> rev-parse --show-toplevel`.

### Phase 0: baseline

```bash
git -C <catalogue>/<bundle> status --short
okf --root <catalogue> check <bundle>
okf --root <catalogue> migrate <bundle>
```

The tree must be clean. Keep the `check` output as the comparison point. Read the whole dry-run: the status mapping, the step counts, the findings.

### Phase 1: rules

Ask the user which actor wrote the current text of each file group, for example one actor for the whole bundle, another for `topics/` and `_archive/`. Build the `--actor` rules from the answers. Add `--verified` only on an explicit user statement.

### Phase 2: apply

```bash
okf --root <catalogue> migrate <bundle> --actor '<rule>' --apply
git -C <catalogue>/<bundle> diff --stat
git -C <catalogue>/<bundle> diff
```

For a large bundle, run it per `<bundle>/<subdir>` or per `--step`. Never run `--apply` before you have read the dry-run with the same flags, and never chain the dry-run and `--apply` in one shell command.

### Phase 3: findings

Fix by hand what the findings list:

- `links/ambiguous`: write the link as `./…`, `../…` or `../<bundle>/…` so that the target is clear.
- `links/unresolvable`, `links/dangling`: correct the target, create the missing concept, or remove the link.
- `paths/not-a-bundle-path`: a host path, a path relative to a repository or prose stays as it is when it is no path of the bundle; otherwise write the path as `/<path from the bundle root>`.
- `timestamp/no-actor-rule`: ask the user for the actor and rerun with a rule that names the file; or leave `timestamp` and list the file in your report.
- `timestamp/tier-drop`, `timestamp/not-mechanical`, `tags/not-mechanical`, `sources/*`, `status/no-decision`, `reserved/reserved-frontmatter`: edit the file by hand as the finding says.
- `reserved/reserved-conflict`: another step also edits the file. Run `--step reserved` alone with `--apply`, then rerun the other steps.
- `frontmatter/unreadable-frontmatter`, `frontmatter/not-utf-8`: migrate leaves the file unchanged. Fix the frontmatter or the encoding by hand.
- `git/dirty`, `git/untracked`, `git/no-repository`: they block `--apply`, because git must be able to restore the file. Commit or stash the file, or work inside a git repository, then rerun. `git/ignored`: migrate leaves the file out of the plan; act only if it should migrate.
- `version/version-blocked`: remove the named blockers, then rerun.

### Phase 4: repeat

```bash
okf --root <catalogue> migrate <bundle> --actor '<rule>'
```

Done when the summary reads `would migrate 0 files` and no finding is left, or each remaining finding is named in your report.

### Phase 5: verify

```bash
okf --root <catalogue> reindex <bundle> --check
okf --root <catalogue> check <bundle>
okf --root <catalogue> check <bundle> --strict
git -C <catalogue>/<bundle> diff --stat
```

Done when:

- `check` ends `OK — 0 violations`, and `check --strict` shows no `okf/link/*`, `okf/provenance/*` or `okf/trust/*` warning.
- `reindex --check` reports `0 stale, 0 uncovered`; else run `reindex <bundle>`.
- The root `index.md` declares `okf_version: "0.3"`.
- The diff holds only the planned files.

## Keys that migrate does not touch

| Old key | Handle by hand |
|---|---|
| `author: <name>` | Keep as an extra key. Move it to `generated.by: human:<id>` only when the user confirms that person wrote the current text. |
| `source`, `url`, `link`, `references` | One `sources` entry per material: `resource`, `id` when cited, `title` when known. |
| `date`, `created`, `updated` | Keep, or use as `generated.at` when `timestamp` is missing and the user agrees. |
| `summary`, `excerpt`, `abstract` | `description`, one sentence. |
| `keywords`, `categories` | `tags`, a block list of registered tags. |
| `review_by`, `expires` | `stale_after`, an absolute time with offset; only when the user supplies the date. |

Add `verified` and `stale_after` only where the user or a record supplies the fact.

## Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| Exit 2, `refusing to write into <bundle>: published copy` | The bundle is read-only here | Migrate the source bundle, with `--mount` |
| Many `timestamp/no-actor-rule` findings | No `--actor` rule names those files | Ask the user for the actor; add a rule |
| `version/version-blocked` after apply | An `ambiguous` link or a fallback remains | Phase 3, then rerun |
| `okf/trust/drift` after apply | Body changed after `generated.at` | A link-only change is no drift; for real edits, set `generated` per write-concepts.md |
| `verified` appeared that nobody confirmed | `--verified` was passed without a user statement | Revert the file with git, rerun without `--verified` |
| Diff contains unrelated changes | The tree was not clean at phase 0 | Revert, start clean; stage explicit paths only |
| `check` clean but another OKF reader fails | Invalid YAML, for example an unquoted `: ` | Quote the value; `check` does not parse YAML |
