---
title: "Output guideline"
description: "The rules every okf command follows for its output: streams, tables and blocks, summaries, the next step, previews, colour and the JSON envelope."
---

Every okf command prints its answer by these seven rules, for people on a terminal and for agents that read `--json`. The helpers are in `go/internal/textout` (tables, blocks, colour, plurals) and `go/internal/envelope` (`envelope.Next`, `envelope.Note`). A preview builds its next step with `Args.Rerun`.

## O1 Streams

stdout carries the answer. Notes (`note: ...`, `envelope.Note`) and errors go to stderr. In `--json` mode a note is an entry of `warnings`.

## O2 Shape

- Rows with the same fields print as a table with a title-case header (`Term  Status`). Columns are separated by two spaces, and no line ends in a space.
- One record, or records with multi-line text, print as a block of `key:  value` lines. The keys are lowercase field names, and the values start in one column. Several blocks are separated by one blank line.
- Page content and pipe payloads print verbatim, with no table, colour, summary or next step. These are `read`, `sync-export`, `info`, `index <bundle>` when it prints the bundle's own index file, `glossary export` to stdout and `glossary render`.

## O3 Summary

The last content line is `<command>: <counts>`, for example `list: 12 concepts` or `reindex: 3 updated, 1 skipped`. Counts use the plural form of the noun (`1 concept`, `3 concepts`). An empty result prints the summary with 0 (`list: 0 concepts`).

## O4 Next

A command that ends in a state with an obvious next action prints it once, as its last output: one line `Next: <step>`. In `--json` mode the same step is the envelope key `next`. A command with no obvious next action prints no `Next:` line, and its `next` is `null`.

The step is a runnable command. A placeholder in angle brackets (`<query>`, `<path>`) stands where the value is unknown. Where no command fits, the step is a short imperative sentence.

## O5 Previews

A preview names its changes with `would ...` and says so in its summary. Its next step is the same command line with the flag that applies the change:

| Preview flag | Next step |
|---|---|
| no `--apply` (commands that write only with `--apply`) | the command line plus `--apply` |
| `--check` | the command line without `--check` |
| `--dry-run` (glossary verbs) | the command line without `--dry-run` |

## O6 Colour

Only state words get colour: a status, a severity or a plan verb.

| Tone | Words |
|---|---|
| red | `error`, `failed`, `refused`, `missing`, `unresolvable` |
| yellow | `warning`, `stale`, `ambiguous`, `unresolved`, `uncovered`, `outdated`, `draft` |
| green | `ok`, `synced`, `resolved`, `current`, `updated`, `written`, `applied`, `approved` |
| peach | `would` |
| blue | `info` |
| grey | `skipped`, `removed` |

The colours are Catppuccin Mocha. Colour shows only when stdout is a terminal. It never shows under `NO_COLOR`, never in `--json` and never in a pipe payload. Columns are padded before they are painted.

## O7 JSON

The `data` of a command keeps its shape. The only change to the envelope is the key `next` (O4); see [JSON output and exit codes](/okf-cli/reference/json-output-and-exit-codes/).
