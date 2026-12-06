---
title: "Where filter: the okf --where expression"
description: "Reference for the okf where filter: grammar, fields, operators, precedence, errors and examples for filtering Markdown frontmatter with okf find and okf list."
---

The `--where` option is the one filter language of okf. It selects concepts (Markdown files with frontmatter) by `type`, `tag`, `path`, status fields and any frontmatter key. This page is the reference for the okf where filter. Every `okf find` and `okf list` run on this page was measured on the golden test catalogue.

## Grammar

An expression is a boolean combination of comparisons.

```text
expr      := or-expr
or-expr   := and-expr ("or" and-expr)*
and-expr  := not-expr ("and" not-expr)*
not-expr  := "not" not-expr | atom
atom      := "(" expr ")" | field op value | field "in" "(" value ("," value)* ")"
```

| Operator | Meaning |
|---|---|
| `=` `!=` | equal, not equal |
| `<` `<=` `>` `>=` | ordered comparison (timestamps compare as instants) |
| `~` | contains |
| `in (a, b)` | equals one of the listed values |
| `and` `or` `not` | combine terms; `not` binds tighter than `and`, `and` tighter than `or` |

Precedence changes the result. Without parentheses `and` is applied first:

```text
$ okf list --where 'type = Guide or type = Runbook and tag = nosuch'
Title            Type   Path                      Description
Getting started  Guide  handbook/getting-started  First steps: accounts, tools, and where to find things
list: 1 concept
Next: okf read <path>

$ okf list --where '(type = Guide or type = Runbook) and tag = nosuch'
list: 0 concepts
```

Quoting rules:

- The characters `!<>=~` never belong to a bare word, so `path~a/b` and `x!=y` need no spaces.
- A bare word may hold letters, digits and `-_./:`.
- Quote every other value with `'...'` or `"..."`, for example `title = "Getting started"`.

:::note
Archived concepts are hidden unless the expression names `archived`.
:::

## Fields

| Field | Matches |
|---|---|
| `type` | the concept type |
| `tag` | one of the concept tags |
| `path` | `<bundle>/<concept-id>` |
| `archived` | `true` or `false` |
| `tier` | `unverified`, `machine-confirmed` or `human-reviewed` |
| `staleness` | `fresh`, `stale` or `malformed`. `malformed` is a `stale_after` that is present and no timestamp; it is never `fresh`. |
| `status` | the status; an absent status counts as `stable` |
| any frontmatter key | a top-level key such as `title`; nested with `a.b`; through lists with `verified.by` or `sources.resource` |

An unknown frontmatter key matches nothing. It is not an error: `color = red` returns no concepts and exits 0.

Timestamp keys compare as instants: `generated.at`, `verified.at`, `stale_after`, `usage_window.from`, `usage_window.to`, `sources.last_modified`, `sources.usage_window.from`, `sources.usage_window.to`. The value must be an RFC 3339 date-time with an offset or a date (read as 00:00:00 UTC), for example `stale_after < 2026-10-01T00:00:00Z` or `stale_after < 2026-10-01`. Quote a value that holds `+`.

## Examples

Select by type, then by a list of tags (`--json` output is shortened to the paths):

```text
$ okf list --where 'type = Runbook' --json
{"command": "list", "ok": true, "data": [{"title": "Deploy", "type": "Runbook", "path": "handbook/ops/deploy", "description": "How to deploy: build, ship, verify", "tier": "human-reviewed", "staleness": "fresh"}, {"title": "Setup", "type": "Runbook", "path": "handbook/ops/setup", "description": "Local setup", "tier": "unverified", "staleness": "fresh"}], "warnings": [], "next": "okf read <path>", "error": null}

$ okf list --where 'tag in (deploy, glossary)'
Title       Type     Path                 Description
Deploy      Runbook  handbook/ops/deploy  How to deploy: build, ship, verify
Glossary    Concept  handbook/glossary    Terms used here: "bundle" and "concept"
wiki-notes  Note     handbook/wiki-notes  Loose notes with many wikilinks
list: 3 concepts
Next: okf read <path>
```

More runs, result as paths:

| Expression | Result |
|---|---|
| `type = Guide or type = Runbook` | handbook/ops/deploy, handbook/getting-started, handbook/ops/setup |
| `path ~ ops/ and not tag = deploy` | handbook/ops/incident-2026, handbook/ops/retired-tool, handbook/ops/setup |
| `status = deprecated` | handbook/ops/retired-tool |
| `staleness = stale` | handbook/ops/incident-2026 |
| `archived = true` | _archive/handbook/old-process |
| `title = "Getting started"` | handbook/getting-started |
| `verified.by = human:golden` | handbook/ops/deploy |
| `generated.at < 2026-01-01T00:00:00Z` | no concepts |

## Errors

A malformed filter is exit 2, class `invalid_input` (see [JSON output and exit codes](/okf-cli/reference/json-output-and-exit-codes/)). The message names the problem and the position.

```text
$ okf list --where 'type ==' ; echo "[exit $?]"
--where: unknown operator '==' at position 6
[exit 2]

$ okf list --where 'type ='
--where: expected a value, found end of expression at position 7

$ okf list --where 'tag = a b'
--where: expected 'and', 'or' or end of expression, found 'b' at position 9

$ okf list --where 'stale_after < 2026-10-01T00:00:00'
--where: stale_after compares instants: = != < <= > >= or in, with an RFC 3339 date-time with an offset (2026-09-23T00:00:00Z) or a date (2026-09-23, 00:00 UTC); quote a value that holds +
```

With `--json` the same failure is an error envelope:

```text
$ okf list --where 'type == Note' --json
{"command": "list", "ok": false, "data": null, "warnings": [], "next": null, "error": {"kind": "invalid_input", "code": 2, "message": "--where: unknown operator '==' at position 6"}}
```

The parser accepts about 247 nested parentheses or 989 `not` in a row.

## Commands that take --where

The same expression language works on six commands:

- [`okf find`](/okf-cli/reference/commands/okf-find/): narrows the ranked hits.
- [`okf list`](/okf-cli/reference/commands/okf-list/): the complete set the expression selects.
- [`okf recent`](/okf-cli/reference/commands/okf-recent/)
- [`okf merge-tags`](/okf-cli/reference/commands/okf-merge-tags/)
- [`okf normalize-tags`](/okf-cli/reference/commands/okf-normalize-tags/)
- [`okf remove-tags`](/okf-cli/reference/commands/okf-remove-tags/)
