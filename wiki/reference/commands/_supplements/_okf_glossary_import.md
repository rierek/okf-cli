`okf glossary import FILE` takes the entries of a Markdown glossary over into the own register, once and on purpose. It is the only way a Markdown glossary enters the register: `show`, `list`, `add`, `validate` and every other verb read the register file and never a Markdown glossary, and nothing runs `import` by itself.

Each entry becomes a term in status `draft`, planned like `okf glossary add` (same generated ID, handle `<scope>.trm.<slug>` and word rules), and all terms are written in one step: the register file gains one line per term at its place in the ID order, and every other line stays byte for byte as it was. The verb finds the shape of the file itself: it reads the file in each shape and keeps the one that yields most entries. An entry that another shape finds is skipped with a note (`entry of shape table; file read as bullets`).

## Shapes

A term cell or bold text is the whole name. A parenthesis stays part of it (`Widget (blue)` and `Widget (red)` are two terms). The definition gives the summary (its first sentence) and, when it is longer, the description.

- `bullets`: `- ` lines under the sections `## Begriffe` and `## Abgrenzungen`. Parts after the bold name are optional, the definition is not.

  ```text
  - **Briefing (BRF)** `brief` (gehört zu Pane) · *gilt*: Overview of one element. Vermeide: Kurzfassung.
  ```

  A parenthesis after the name, a backtick key and `(kurz X)` are aliases, `gehört zu X` is the parent (the parent may come later in the file; a parent that no term of the register or the file holds, that is ambiguous, or that would make a loop is left out with a note), and `Vermeide:` lists the `avoid` entries. References such as `(A-568)` stay in the definition text.

- `table`: every table whose header has a term column (`term` or `begriff`) and a definition column (`definition` or `bedeutung`); other tables are no entries.

  ```text
  | Term | Definition |
  |------|------------|
  | Heron | A tall wading bird. It fishes at dawn. |
  ```

- `linked`: every `- ` line after the frontmatter, in one of two forms. The term is the bold text or the link label, then the separator (`—` after bold text; `—`, `-` or `:` after a link), then the definition. A link at the end of the line (`→ [text](target)`) or the target of the label link becomes a `documentation` reference; the end link wins when both are there. The bullets sections (`Begriffe`, `Abgrenzungen`) are not needed. A line is skipped as `unreadable line` when the label holds a `]`, the target holds parentheses or a space (a link title), or the separator is `--`, an en dash (`–`) or lacks a space on one side.

  ```text
  - **Gizmo** — A small device that does things. → [Gizmo page](/pages/gizmo.md)
  - [Facet](/pages/facet.md) — One side of a thing.
  ```

## Skip notes

The report has one line per entry and per skipped line, in the order of the file. Nothing is dropped silently.

- `imported NAME as draft`: the term is in the plan and the write happened. With `--dry-run` the line reads `would import NAME as draft`. A note in parentheses tells what the import left out (a parent that is missing, ambiguous or would make a loop).
- `skipped line N: NAME: …`: the entry is skipped. Its name, an alias or an `avoid` entry equals the name, an alias or an `avoid` entry of another term (case-blind, by slug), and the note names that term as `handle#id`. The other term may be one of the register or an earlier entry of the same file. A missing name or definition is a reason too. The first entry of the file wins over a later one with the same words.
- `skipped line N: unreadable line: …`: a line in the zone matches no pattern of the shape: a bullet that is no entry, a table row with a missing cell, an indented continuation line.

A second run on the same file imports nothing: every entry is skipped with a note that names the term from the first run. A file without any entry (it is no glossary of a known shape) is refused; the refusal lists its unreadable lines.

## Options

- `--dry-run`: print the same report with `would import` for `imported`, then the summary line `import: N would import, M skipped`; write nothing and print the same command without `--dry-run` as the Next step.

## Example

```text
$ okf glossary import birds.md
imported Heron (grey) as draft
imported Swift as draft
imported Nest as draft
imported Tab Row as draft
skipped line 13: unreadable line: | broken row |
skipped line 14: unreadable line: | Egg | | x |
imported Pipe as draft
imported Feder as draft
import: 6 imported, 2 skipped
Next: okf glossary validate
$ okf glossary import birds.md
skipped line 9: Heron (grey): name "Heron (grey)" is taken: name "Heron (grey)" of demo.trm.heron-grey#54c7
skipped line 10: Swift: name "Swift" is taken: name "Swift" of demo.trm.swift#90ce
skipped line 11: Nest: name "Nest" is taken: name "Nest" of demo.trm.nest#9a50
skipped line 12: Tab Row: name "Tab Row" is taken: name "Tab Row" of demo.trm.tab-row#e274
skipped line 13: unreadable line: | broken row |
skipped line 14: unreadable line: | Egg | | x |
skipped line 15: Pipe: name "Pipe" is taken: name "Pipe" of demo.trm.pipe#34f8
skipped line 27: Feder: name "Feder" is taken: name "Feder" of demo.trm.feder#5df4
import: 8 skipped
```

## JSON output

`--json` prints the plan of the verb as `okf glossary add` does (`verb`, `scope`, `file`, `changes[]`, `refusals[]`, `findings[]`, `applied`) and adds `source` (the file), `shape`, `imported[]` (`line`, `name`, `id`, `handle`, and `note` when the import left something out) and `skipped[]` (`line`, `reason`, and for an entry `name` and `term`, the `handle#id` of the term in the way). `--dry-run --json` has `applied: false`.

## Dependent warnings

Before the write, the verb looks at the other registers the host gives (the registers the user config maps, `okf.config.toml`; at a KC root the published ones) and prints what the write does there, as `note:` lines on stderr (`warnings` of the envelope with `--json`). The write happens anyway and the exit code stays 0: a foreign project never blocks the origin. The last note, `dependent registers not checked: ...`, names what was not looked at: registers the host could not read, registers it does not map, and the documents of other roots. `--dry-run` prints the same notes. A write that changes nothing another register can see prints nothing.

`import` creates draft terms. A draft is invisible to other registers, so `import` prints a dependent warning only when a term it adds changes what another register reaches; in practice it prints none. The check still runs once for the whole file.
