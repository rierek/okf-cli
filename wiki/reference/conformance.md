---
title: "OKF conformance of okf-cli"
description: "How okf-cli conforms to OKF 0.3: it checks bundles like the reference validator, and adds catalogue functions that stay outside the specification: cross-bundle links, external bundles."
---

## OKF conformance of okf-cli

**okf-cli reads, checks and writes OKF 0.3 bundles. For a single bundle it gives the verdict of the reference validator; the catalogue functions on top of it are listed here and bounded.**

## What okf-cli checks as a 0.3 validator

`okf check` runs the rules whose ID starts with `okf/` on every bundle. They implement the normative text of the [OKF 0.3 specification](https://github.com/open-knowledge-format/open-knowledge-format): frontmatter, concepts, strings and tags, trust and lifecycle fields, path fields and body links, the reserved files `index.md` and `log.md`, the bundle root and Attested Computations. Each rule names its spec section: `okf rule <rule-id>` prints it with the code of `validate.py`, the reference validator of the spec, and a fix hint.

The conformance is tested, not asserted:

- The four example bundles of the spec (`acme_retail`, `crypto_bitcoin`, `ga4`, `stackoverflow`) give no error and no warning.
- Every one of the 33 codes of `validate.py` at spec commit 527e81a is the code of a rule below, and the test suite holds a bundle for each code whose findings equal the recorded output of `validate.py`.

The table lists the rules that carry a code.

| Code | Rule | Severity | Spec |
|---|---|---|---|
| E002 | `okf/frontmatter/parseable` | error | §4 |
| E004 | `okf/reserved/index-frontmatter` | error | §8 |
| E005 | `okf/reserved/log-heading` | error | §9 |
| E006 | `okf/reserved/log-frontmatter` | error | §9 |
| E007 | `okf/frontmatter/duplicate-key` | error | §4 |
| W101 | `okf/provenance/usage-window` | warning | §5.1 |
| W101 | `okf/format/timestamp` | warning | §5 |
| W102 | `okf/trust/generated` | warning | §5.2 |
| W103 | `okf/format/actor` | warning | §7 |
| W104 | `okf/trust/verified` | warning | §5.2 |
| W105 | `okf/lifecycle/status` | warning | §5.4 |
| W106 | `okf/provenance/source-resource` | warning | §5.1 |
| W107 | `okf/provenance/source-id` | warning | §5.1 |
| W108 | `okf/provenance/footnote` | warning | §5.1 |
| W109 | `okf/provenance/usage-count` | warning | §5.1 |
| W110 | `okf/frontmatter/tags-list` | warning | §4.1 |
| W111 | `okf/computation/runtime` | warning | §10.2 |
| W112 | `okf/computation/block` | warning | §10.3 |
| W113 | `okf/computation/parameters` | warning | §10.2 |
| W114 | `okf/computation/contract` | warning | §10.2 |
| W115 | `okf/link/resolves` | warning | §6.1 |
| W116 | `okf/link/path-field` | warning | §6.2 |
| W117 | `okf/frontmatter/string-value` | warning | §4 |
| W118 | `okf/reserved/log-order` | warning | §9 |
| W119 | `okf/link/path-field-fallback` | warning | §6.2 |
| W120 | `okf/concept/not-concept` | warning | §3.2 |
| W122 | `okf/format/date-only` | warning | §5 |
| W123 | `okf/lifecycle/superseded-by` | warning | §5.4 |
| W125 | `okf/bundle/root-index` | warning | §8.1 |
| W126 | `okf/computation/single-block` | warning | §10.3 |
| I201 | `okf/lifecycle/stale-after` | info | §5.5 |
| I203 | `okf/frontmatter/extension-prefix` | info | §4.1 |
| I204 | `okf/trust/current` | info | §5.3 |
| I205 | `okf/computation/attester` | info | §10.2 |

The rules without a code are catalogue functions or information about okf-cli: the `kc/` rules and `okf/bundle/version`. `okf rule` lists all of them.

## The catalogue deviation

A catalogue is a directory of bundles. The specification knows one bundle and says that a link target outside the bundle root is external. okf-cli resolves some of those links anyway, as a function of the catalogue. The deviation has three bounds.

- **Cross-bundle relative links are catalogue edges outside §6.** A link `../<bundle>/concept.md` from one bundle into another is written and read by okf-cli as an edge of the catalogue. A foreign 0.3 consumer treats it as external. `validate.py --strict` stays clean for it, and so do the `okf/` rules: they never report a link that leaves its bundle root. The `kc/link/resolves` rule reports a missing target in another bundle.
- **The catalogue kind applies only from an own bundle.** A link or path field leaves its bundle and lands in the catalogue only when the source is a bundle of the catalogue that is not listed as external, and the target is the root of a bundle the catalogue knows or a listed file of the catalogue root. Every other target outside the bundle root is external and never read.
- **Links that leave an external bundle are never followed.** A bundle listed under `external` in `.okf.toml` is read only and checked only by the `okf/` rules. okf-cli does not follow a link out of it, does not read the target and writes nothing into it.

A bundle that declares `okf_version: "0.3"` gets the §6 reading and nothing else. A bundle that declares 0.2 or nothing also gets two fallbacks, reported as information or warning so that `okf migrate` can remove the need: a bare path field that holds from the bundle root, and a `/<bundle>/…` link that holds from the catalogue root.

On a single bundle only the `okf/*` rules run; in a catalogue the `kc/*` rules run too, each finding names its `profile`, and `--ignore 'kc/*'` leaves the spec rules.

## Related

- [Conformance checks](/okf-cli/features/conformance-checks/): output of `okf check` and where the rules run
- [Concepts](/okf-cli/overview/concepts/): bundle root detection and the §6 link form
- [Frontmatter and types](/okf-cli/reference/frontmatter-and-types/)
- [`okf rule`](/okf-cli/reference/commands/okf-rule/)
