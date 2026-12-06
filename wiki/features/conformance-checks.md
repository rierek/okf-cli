---
title: "Conformance checks"
description: "Validate markdown frontmatter and links: okf check scans a catalogue against the OKF 0.3 rules and the local invariants of the catalogue."
---

## Conformance checks: validate markdown frontmatter and links

**Run `okf check` to see which concepts break the OKF rules, then fix them before they reach readers or CI.**

All outputs on this page come from okf 0.3. They were run with the `okft` test binary against a throwaway copy of the test catalogue of the okf repository (`tests/catalogue`).

## How it looks

```text title="okf --root <catalogue> check recipes (summary, first group, last lines)"
RULE                              SEVERITY  COUNT  WHAT TO DO
kc/asset/placement                error         1  Move the asset into `assets/`.
okf/lifecycle/status              warning       3  Set `status` to draft, stable or deprecated.
kc/frontmatter/tags-block-form    warning       2  Rewrite `tags` as a block list.
okf/lifecycle/superseded-by       warning       2  Set `status: deprecated`, or remove `superseded_by`.
okf/link/path-field               warning       2  Write the path relative to the file or `/`-rooted from the bundle root;
                                                   a host path names nothing in the bundle.
kc/frontmatter/english-keys       warning       1  Rename the German key to its English form.
kc/markup/xml-like-tags           warning       1  Run `okf fix-xml-tags` or wrap the placeholder in backticks.
kc/tag/registered                 warning       1  Add the tag to TAGS.md or use a registered one.
okf/bundle/root-index             warning       1  Add `okf_version: "0.3"` to the frontmatter of the root index.md, or
                                                   create it.
okf/link/resolves                 warning       1  Fix the link target or create the file.
kc/link/legacy-link               info          2  Run `okf migrate` to rewrite the link for 0.3.
okf/bundle/version                info          1  Run `okf migrate` for a 0.2 or undeclared bundle: its step `version`
                                                   sets `okf_version: "0.3"` in the root index.md once the bundle needs no
                                                   legacy fallback and holds no ambiguous link. A newer version is checked
                                                   best effort.
okf/frontmatter/extension-prefix  info          1  Rename the key to `x-<name>`, or suppress the rule with `ignore_rules`
                                                   in .okf.toml.

kc/asset/placement (error, 1)
  PATH                  MESSAGE
  recipes/shopping.txt  non-md file outside assets/
…

1 VIOLATIONS (1 error) · also listed: 14 warnings, 4 info
Next: okf migrate
[exit 4]
```

The report has four parts. A **summary table** lists each failing rule with its severity, its count and what to do. Errors come first, then warnings, then info; within a severity the rule with the most findings comes first. Below it, the findings sit **grouped by rule** as a table of path and message, in the order of the summary. The count line gives the count and the severities behind it: in parentheses what counts, then `also listed` what only prints. A **next step** follows as the last line where one command clears a rule, such as `okf migrate` for a bundle that declares an older `okf_version`. Here the count is 1: only the `error` finding counts, and the 14 warnings and 4 info findings are listed. A run without a counting finding ends with `OK — 0 violations`. The layout has no colour and no escape sequence, so a pipe and a terminal show the same text. Run `okf check --strict` to count the warnings too, and `okf rule <rule-id>` for the spec section, the matching code of the reference validator and the fix hint of one rule.

## Why it matters

**One command names every concept that breaks the rules, with the rule ID and the file.**

## What you get

- **A finding per rule and file.** Pass `<bundle>` or `<bundle>/<subdir>` to limit the scan. Without a target, `okf check` scans the whole catalogue.
- **Tuning.** `--ignore PATTERN` suppresses a rule: an exact rule ID or a prefix ending in `*` (`kc/*`, `okf/link/*`). The option is repeatable. Suppressed findings neither print nor count. `--strict` counts warnings toward the exit code.
- **A JSON envelope for CI.** `--json` prints one envelope. The findings are in `data.findings`, each with `rule`, `severity`, `path` and `message`. `data.summary` has one row per rule with `rule`, `severity`, `count` and `fix`, in the order of the text summary. When findings exist, the envelope has `ok: false` and the same data rides in the error (`error.kind` is `non_conformant`).
- **Verification dates.** `okf verify --by ACTOR <bundle>/<concept-id>` records that a person or process checked a concept against its sources. It appends `{by, at}` to the `verified` list in the frontmatter. It writes at once, without a preview.
- **A wikilink report.** `okf wikilinks` lists every Obsidian `[[…]]` link with its status: `resolved`, `ambiguous` or `unresolved`.

```text title="okf --root <catalogue> verify --by human:erik handbook/glossary"
verify: verified handbook/glossary by human:erik at 2026-12-06T18:47:22Z
```

```yaml title="handbook/glossary.md, frontmatter after verify"
verified:
  - by: human:erik
    at: 2026-12-06T18:47:22Z
```

```text title="okf --root <catalogue> wikilinks (excerpt)"
Status      Region  Source                       Link
resolved    body    handbook/getting-started.md  [[glossary]]
resolved    body    handbook/getting-started.md  [[deploy|the deploy page]]
unresolved  body    handbook/getting-started.md  [[does-not-exist]]
…
wikilinks: 13 links, 11 resolved, 0 ambiguous, 2 unresolved
Next: okf --root <catalogue> wikilinks --unresolved
```

`okf wikilinks` exits 0 even when links are unresolved. Use `--unresolved` to list only the broken ones. The rule `kc/link/wikilink-resolvable` raises them as warnings in `okf check`.

## Details

- **Two rule families.** Rule IDs that start with `okf/` check the [OKF 0.3 specification](/okf-cli/reference/conformance/): frontmatter, concepts, trust and lifecycle fields, links and path fields, reserved files, Attested Computations. IDs that start with `kc/` are local invariants of a catalogue, such as registered tags and types, ctx bundle health, sync blocks and the drift of `generated`.
- **Where the rules run.** The `okf/` rules run on every bundle, whatever `okf_version` it declares, and on a directory that is a single bundle. The version only picks the link reading: a bundle that declares 0.3 resolves `/` and bare path values as §6 says; a bundle that declares 0.2 or nothing also gets the 0.2 fallbacks: a `/<bundle>/…` link that holds only from the catalogue root is reported as `INFO kc/link/legacy-link`, a bare path field that holds only from the bundle root as `okf/link/path-field-fallback`, and `okf/bundle/version` points to `okf migrate`. The `kc/` rules run only in a catalogue (a root with `.okf.toml`, or `SPEC.md` with `TYPES.md`), in bundles that are not listed under `external`, and not on files below a `_`-prefixed directory or `assets/`.
- **Severity.** `error` sets the exit code: unreadable or duplicate frontmatter, frontmatter in a reserved file, and the `kc/` structure errors. `warning` prints, but changes the exit code only with `--strict`. `info` prints and never counts.
- **Trust and lifecycle fields.** The rules read `generated`, `sources`, `verified`, `status`, `superseded_by` and `stale_after`. Example: `okf/trust/generated` reports a `generated` field without a non-empty `by`; `okf/lifecycle/status` reports a `status` outside draft, stable and deprecated. See [Frontmatter and types](/okf-cli/reference/frontmatter-and-types/).
- **Links.** `okf/link/resolves` reports a link in the body whose target lies in the bundle and does not exist. `okf/link/path-field` does the same for path fields such as `resource` and `superseded_by`. A link that leaves the bundle root is no business of the `okf/` rules; `kc/link/resolves` reports a missing target in another bundle of the catalogue.
- **Exit code.** Findings that count give exit 4 (`NonConformant`). A target that is not a directory gives exit 3. See [JSON output and exit codes](/okf-cli/reference/json-output-and-exit-codes/).
- **No git, no drift check.** Outside a git repository, `okf check` prints `note: drift check skipped: the catalogue root is not inside a git repository` on stderr and runs the other rules.

## Limits

- Reference definitions (`[id]: target`) count like inline links, and a destination in angle brackets (`[x](<a b.md>)`) is read as CommonMark reads it. The reference validator of the spec reads neither.
- `okf check` is read-only. It reports problems and does not fix them.

## Reference

- [`okf check`](/okf-cli/reference/commands/okf-check/)
- [`okf rule`](/okf-cli/reference/commands/okf-rule/)
- [OKF 0.3 conformance](/okf-cli/reference/conformance/)
- [`okf verify`](/okf-cli/reference/commands/okf-verify/)
- [`okf wikilinks`](/okf-cli/reference/commands/okf-wikilinks/)
- [`okf ctx check`](/okf-cli/reference/commands/okf-ctx-check/)
- [JSON output and exit codes](/okf-cli/reference/json-output-and-exit-codes/)
