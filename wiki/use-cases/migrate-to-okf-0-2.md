---
title: "Migrate to OKF 0.2"
description: "Migrate a catalogue to OKF 0.2 frontmatter with okf migrate: timestamp to generated, status rules, dry run first. Open Knowledge Format upgrade."
---

# Migrate to OKF 0.2: `okf migrate`

**`okf migrate` turns `timestamp` into `generated` and maps old `status` values to the OKF 0.2 set, and it shows every change before it writes one.** The output below comes from okf 0.2.5 on a throwaway copy of the test catalogue.

## Set it up

1. Put the catalogue under git and commit, so the migration lands as one reviewable diff and `--apply` can restore every file.
2. Decide who made the content. `migrate` never reads git history or guesses an author: the step `timestamp` writes `generated: {by, at}` only for files that an `--actor` rule names, for example `--actor '*@topics=process:working-topics' --actor '*=human:erik'`. A selector is `*` or a type, each optionally with `@topics` (files under a topic root: `topics/` directly under the bundle root with a `topics.md` of type `TopicAnchor`) or `@archive` (files below `<bundle>/_archive/`); the most specific selector wins, in the order `<Type>@archive`, `*@archive`, `<Type>@topics`, `<Type>`, `*@topics`, `*`. A file with `timestamp` that no rule names stays and is a finding of kind `no-actor-rule`. A file without `type` is named by no rule, not even `*`. A `timestamp` after the current time is refused (`timestamp-in-future`, the file stays), because it would never be outdated as `generated.at`. `at` is the text of `timestamp` (a date gets `T00:00:00Z`); a file that has `generated` keeps it and loses only `timestamp`.

   `migrate` writes a `verified` event only for a rule you give: `--verified '*=human:erik'` appends `{by: human:erik, at: <timestamp>}` to `verified` for the files whose most specific selector (of `--actor` and `--verified`) is named by a `--verified` rule; a more specific `--actor` selector without a `--verified` rule means no event, with no fallback. Existing `verified` entries stay, and a single mapping becomes a list. A file that has `generated` and a `timestamp` older than `generated.at` gets no event (finding `timestamp-older-than-generated`). A `human:` actor in `--verified` confirms every file the rule selects as human-reviewed: the preview lists each of them as `verified <path>`, so read that list before `--apply`. `migrate` never lowers the trust tier of a file: when the new `generated.at` would make the existing `verified` events non-current, the file stays as it is and the finding is `tier-drop`.
3. Run `okf migrate` without `--apply`. It is a dry run.

```text title="Dry run (first lines)"
$ okf --root <catalogue> migrate recipes
status mapping:
  active -> stable (1 file(s))
  obsolete -> deprecated (1 file(s))
  todo -> draft (1 file(s))
--- a/recipes/bread.md
+++ b/recipes/bread.md
@@ -5,8 +5,10 @@
 tags:
   - food
   - bread
-timestamp: 2025-12-02T08:00:00Z
-status: todo
+generated:
+  by: human:golden
+  at: '2026-10-18T22:07:21+02:00'
+status: draft
 ---
 
 # Bread
```

The dry run exits 0 and leaves the files untouched.

## Work through it

1. Read the status mapping table. It counts the concepts for each old value.
2. Look for `finding` lines. Each names the file, the step and the kind of the point. A status value without a recorded decision is not changed:

   ```text title="Concept with no decision"
   $ okf --root <catalogue> migrate handbook
   status mapping:
     maybe-later -> (no decision) (1 file(s))
     obsolete -> deprecated (1 file(s))
     stable -> stable (1 file(s))
   step status: 1 file(s)
   step sources: 0 file(s)
   step timestamp: 0 file(s)
   (diffs of the changed files)
   finding handbook/wiki-notes.md [status/no-decision]: no recorded decision for status value 'maybe-later'
   migrate: would migrate 1 file(s), 1 finding(s); dry-run: re-run with --apply
   ```

   Edit such a file by hand to `draft`, `stable` or `deprecated`.
3. Write the changes with `--apply`, then review `git diff`. `--apply` writes only files that git can restore: it refuses when a file of the plan has uncommitted changes (modified or staged), is untracked, or lies outside a git work tree, names every such file and writes nothing. Commit or stash them first. A dry run lists these files as findings of step `git` (kinds `dirty`, `untracked`, `no-repository`) and exits 0. A file that git ignores is left out of the plan and reported with kind `ignored`. Other dirty files of the repository do not block.
4. Run `okf check`. The rules `okf/trust/generated` and `okf/lifecycle/status` report what is still wrong:

   ```text title="Remaining findings after the run"
   $ okf --root <catalogue> check
   ERROR    okf/trust/generated  handbook/wiki-notes.md  (`generated` has no non-empty `by`)
   ERROR    okf/lifecycle/status handbook/wiki-notes.md  (`status` is `maybe-later`, not draft, stable or deprecated)
   ```

:::caution
`migrate` patches frontmatter line by line. A file it cannot patch ends the whole run with exit 2 and `<path>: <reason>`, and nothing is written, also in a dry run. Fix that file by hand and run again. See [known limitations](/okf-cli/known-limitations/).
:::

`migrate` runs named steps in a fixed order: `status`, `sources`, `paths`, `reserved`, `tags`, `timestamp`. Step `paths` brings the path fields (`resource`, `superseded_by`, `sources[].resource`, and the others of §6.2) to the 0.3 form: `/<own-bundle>/x.md` becomes `/x.md`, a value that names a file of another bundle becomes a relative path, a bare value that only the 0.2 fallback finds from the bundle root gets a leading `/`. A value that names no file (a host path, a path from outside the bundle, prose) stays and is a finding of kind `not-a-bundle-path`. Step `reserved` removes the frontmatter of a subdirectory `index.md` or a `log.md` when it is empty or holds only `okf_version`, and keeps the body byte for byte; frontmatter with other keys stays and is a finding of kind `reserved-frontmatter`, and the `index.md` at the root of a bundle is never touched. When another step edits the same file, the frontmatter stays and the finding has the kind `reserved-conflict`; run `--step reserved` alone. Step `tags` writes a scalar `tags` value with commas as a flow list (`tags: a, b` becomes `tags: [a, b]`). `reserved` runs before `timestamp`. `--step <name>` (repeatable) plans only the named steps, still in that order; an unknown name exits 2 and lists the known ones. Each file is one change, whatever the number of steps. The run covers every `.md` file of your own bundles, reserved files and `assets/` included. An external bundle or a published copy is left out and reported as `read-only`, and naming one as the target is refused.

For scripts, `--json` prints the envelope with `data` = `{applied, steps, files, findings, status_mapping, read_only}`. `steps` holds `{step, files}` for each step that ran, `findings` holds `{path, step, kind, detail}`.

## What you get

Files that carry `generated` (`by`, `at`) in place of `timestamp`, and `status` values from the set `draft`, `stable`, `deprecated`. A file you fixed by hand after a `finding` line passes the same two rules.

## Limits

- `migrate` exits 0 on success and 2 for a file the patcher refuses. A path that is not a directory exits 3.
- `okf check` can report findings unrelated to the migration. Read the rule names.

## Reference

- [`okf migrate`](/okf-cli/reference/commands/okf-migrate/)
- [`okf check`](/okf-cli/reference/commands/okf-check/)
- [Troubleshooting](/okf-cli/overview/troubleshooting/)
