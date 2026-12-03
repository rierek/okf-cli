---
title: "Conformance checks"
description: "Validate markdown frontmatter and links: okf check scans a catalogue against the OKF 0.3 rules and the local invariants of the catalogue."
---

## Conformance checks: validate markdown frontmatter and links

**Run `okf check` to see which concepts break the OKF rules, then fix them before they reach readers or CI.**

All outputs on this page come from okf 0.3. They were run with the `okft` test binary against a throwaway copy of the test catalogue of the okf repository (`tests/catalogue`).

## How it looks

```text title="okf --root <catalogue> check recipes"
ERROR    kc/asset/placement   recipes/shopping.txt  (non-md file outside assets/)
WARNING  okf/lifecycle/status recipes/bread.md  (`status` is 'todo', not draft, stable or deprecated; consumers treat it as not current)
WARNING  okf/link/resolves    recipes/drafts/ideas.md  (link target 'pie.md' is not in the bundle)
WARNING  okf/bundle/root-index recipes/index.md  (add okf_version: "0.3" to the root index.md)
WARNING  kc/frontmatter/tags-block-form recipes/overview.md  (tags field uses inline form — local convention requires YAML block-list)
WARNING  okf/lifecycle/status recipes/pasta.md  (`status` is 'active', not draft, stable or deprecated; consumers treat it as not current)
WARNING  okf/link/path-field  recipes/salad.md  (`superseded_by` 'recipes/soup' does not resolve to a file in the bundle)
WARNING  okf/lifecycle/superseded-by recipes/salad.md  (`superseded_by` has a meaning only with `status: deprecated`)
WARNING  kc/frontmatter/tags-block-form recipes/soup.md  (tags field uses inline form — local convention requires YAML block-list)
WARNING  kc/markup/xml-like-tags recipes/soup.md  (angle-bracket placeholder(s) not in code-fence: <size>)
WARNING  okf/lifecycle/status recipes/soup.md  (`status` is 'obsolete', not draft, stable or deprecated; consumers treat it as not current)
WARNING  kc/tag/registered    recipes/stew.md  (tag `misc` not registered in TAGS.md)
WARNING  kc/frontmatter/english-keys recipes/stew.md  (German frontmatter key(s): beschreibung, titel)
WARNING  okf/link/path-field  recipes/stew.md  (`superseded_by` 'handbook/ops/deploy' does not resolve to a file in the bundle)
WARNING  okf/lifecycle/superseded-by recipes/stew.md  (`superseded_by` has a meaning only with `status: deprecated`)
INFO     okf/bundle/version   recipes/index.md  (bundle declares no okf_version; run `okf migrate`; its step version sets okf_version to 0.3)
INFO     kc/link/legacy-link  recipes/overview.md  (link '/recipes/bread.md' holds only from the catalogue root; `okf migrate` rewrites it for 0.3)
INFO     kc/link/legacy-link  recipes/soup.md  (link '/recipes/bread.md' holds only from the catalogue root; `okf migrate` rewrites it for 0.3)
INFO     okf/frontmatter/extension-prefix recipes/stew.md  (extension keys without the `x-` prefix: beschreibung, titel)
1 VIOLATIONS
[exit 4]
```

Each line has the form `SEVERITY  rule-id  path  (message)`. The last line counts the violations. Here the count is 1: only the `ERROR` line counts. Run `okf check --strict` to count the warnings too, and `okf rule <rule-id>` for the spec section, the matching code of the reference validator and the fix hint of one rule.

## Why it matters

**One command names every concept that breaks the rules, with the rule ID and the file.**

## What you get

- **A finding per rule and file.** Pass `<bundle>` or `<bundle>/<subdir>` to limit the scan. Without a target, `okf check` scans the whole catalogue.
- **Tuning.** `--ignore PATTERN` suppresses a rule: an exact rule ID or a prefix ending in `*` (`kc/*`, `okf/link/*`). The option is repeatable. Suppressed findings neither print nor count. `--strict` counts warnings toward the exit code.
- **A JSON envelope for CI.** `--json` prints one envelope. The findings are in `data.findings`, each with `rule`, `severity`, `path` and `message`. When findings exist, the envelope has `ok: false` and the same data rides in the error (`error.kind` is `non_conformant`).
- **Verification dates.** `okf verify --by ACTOR <bundle>/<concept-id>` records that a person or process checked a concept against its sources. It appends `{by, at}` to the `verified` list in the frontmatter. It writes at once, without a preview.
- **A wikilink report.** `okf wikilinks` lists every Obsidian `[[…]]` link with its status: `resolved`, `ambiguous` or `unresolved`.

```text title="okf --root <catalogue> verify --by human:erik handbook/glossary"
verified handbook/glossary by human:erik at 2026-12-03T05:02:32Z
```

```yaml title="handbook/glossary.md, frontmatter after verify"
verified:
  - by: human:erik
    at: 2026-12-03T05:02:32Z
```

```text title="okf --root <catalogue> wikilinks (excerpt)"
resolved   body        handbook/getting-started.md  [[glossary]]
resolved   body        handbook/getting-started.md  [[deploy|the deploy page]]
unresolved body        handbook/getting-started.md  [[does-not-exist]]
```

`okf wikilinks` exits 0 even when links are unresolved. Use `--unresolved` to list only the broken ones. The rule `kc/link/wikilink-resolvable` raises them as warnings in `okf check`.

## Details

- **Two rule families.** Rule IDs that start with `okf/` check the [OKF 0.3 specification](/okf-cli/reference/conformance/): frontmatter, concepts, trust and lifecycle fields, links and path fields, reserved files, Attested Computations. IDs that start with `kc/` are local invariants of a catalogue, such as registered tags and types, ctx bundle health, sync blocks and the drift of `generated`.
- **Where the rules run.** The `okf/` rules run on every bundle, whatever `okf_version` it declares, and on a directory that is a single bundle. The version only picks the link reading: a bundle that declares 0.3 resolves `/` and bare path values as §6 says; a bundle that declares 0.2 or nothing also gets the 0.2 fallbacks: a `/<bundle>/…` link that holds only from the catalogue root is reported as `INFO kc/link/legacy-link`, a bare path field that holds only from the bundle root as `okf/link/path-field-fallback`, and `okf/bundle/version` points to `okf migrate`. The `kc/` rules run only in a catalogue (a root with `.okf.toml`, or `SPEC.md` with `TYPES.md`), in bundles that are not listed under `external`, and not on files below a `_`-prefixed directory or `assets/`.
- **Severity.** `ERROR` sets the exit code: unreadable or duplicate frontmatter, frontmatter in a reserved file, and the `kc/` structure errors. `WARNING` prints, but changes the exit code only with `--strict`. `INFO` prints and never counts.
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
