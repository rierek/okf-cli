---
title: "Glossary: one register of project terms"
description: "The glossary register holds the terms and collections of a project. Look terms up, edit them with plan and dry-run, put them into documents and check them with okf glossary."
---

# Glossary: one register of project terms

**A project keeps its own words in one register. okf looks them up, changes them safely and keeps them current in documents.**

Every project uses words with a fixed meaning: "capability", "bundle", "root". The register is the single place where these words are defined. Readers and agents ask the register instead of guessing.

## How it looks

Look up a term by its name, an alias, its handle or its ID:

```text title="okf glossary show Aktivität --available"
2 hits:

ham.trm.aktivitaet#1b01  term  [own]
  ## summary ##
  Aktivität — What a person does (ham).

  ## Fields ##
  status: approved

tem.trm.aktivitaet#1b01  term  [available]
  ## summary ##
  Aktivität — What happens in a project (tem).

  ## Fields ##
  status: approved
```

Change it with a plan first. `--dry-run` prints the plan and the diff, and writes nothing:

```text title="okf glossary add --dry-run"
$ okf glossary add --name Facet --summary "A named function area." --alias Facette@de --parent root --dry-run
would add demo.trm.facet#b4c0  term  draft
--- a/b/register.jsonl
+++ b/b/register.jsonl
@@ -7,3 +7,4 @@
 {"id": "6a07", "handle": "demo.trm.groesse", "kind": "term", "name": "Größe", "language_neutral": true, "summary": "A size.", "status": "approved"}
 {"id": "7b08", "handle": "demo.trm.template", "kind": "term", "name": "Template", "aliases": [{"name": "Schablone"}], "summary": "A form to fill in.", "status": "approved"}
 {"id": "8d09", "handle": "demo.trm.pattern", "kind": "term", "name": "Pattern", "aliases": [{"name": "Schablone"}], "summary": "A form to follow.", "description": "Draft: not yet agreed.", "status": "draft"}
+{"id": "b4c0", "handle": "demo.trm.facet", "kind": "term", "name": "Facet", "aliases": [{"name": "Facette", "lang": "de"}], "summary": "A named function area.", "status": "draft", "parents": ["0a01"]}
add: 1 would be added
Next: okf glossary add --name Facet --summary 'A named function area.' --alias Facette@de --parent root
```

## Why it matters

**One authority per word.** A term has one definition, one ID and one owner. Documents, other projects and the TUI point to it instead of copying it.

## What you get

```mermaid
flowchart LR
  R[(Register)] --> S[show / list]
  R --> W[add / set / rename / remove]
  R --> C[collections: assign / render]
  C --> D[blocks in documents: insert / update]
  R --> V[validate schema / data / docs]
  R --> X[reference: terms of other projects]
```

- [`okf glossary show`](/okf-cli/reference/commands/okf-glossary-show/) finds an entry by name, alias, handle or ID. [`okf glossary list`](/okf-cli/reference/commands/okf-glossary-list/) prints the own terms and the terms they reference as one compact index.
- [`okf glossary add`](/okf-cli/reference/commands/okf-glossary-add/), [`set`](/okf-cli/reference/commands/okf-glossary-set/), [`rename`](/okf-cli/reference/commands/okf-glossary-rename/) and [`remove`](/okf-cli/reference/commands/okf-glossary-remove/) change the register.
- [`okf glossary assign`](/okf-cli/reference/commands/okf-glossary-assign/) and [`unassign`](/okf-cli/reference/commands/okf-glossary-unassign/) fill collections. [`render`](/okf-cli/reference/commands/okf-glossary-render/) prints one.
- [`okf glossary insert`](/okf-cli/reference/commands/okf-glossary-insert/) and [`update`](/okf-cli/reference/commands/okf-glossary-update/) keep collections in documents.
- [`okf glossary validate`](/okf-cli/reference/commands/okf-glossary-validate/) checks schema, data and documents.
- [`okf glossary reference`](/okf-cli/reference/commands/okf-glossary-reference/) uses a term of another project. [`impact`](/okf-cli/reference/commands/okf-glossary-impact/) lists who uses a term.
- [`okf glossary import`](/okf-cli/reference/commands/okf-glossary-import/) takes a Markdown glossary over once as draft terms. [`export`](/okf-cli/reference/commands/okf-glossary-export/) prints the register as Markdown.

The [`okf glossary` overview](/okf-cli/reference/commands/okf-glossary/) lists all verbs.

## Details

### Register, scope, handle and ID

The **register** is one JSONL file per project, one record per line, sorted by ID. The root names it in its `.okf.toml`:

```toml title=".okf.toml"
[register]
scope = "demo"                    # the register name; the first part of every handle
file = "registers/demo.jsonl"     # path inside the root
```

- The **scope** is the name of the register. It is the first part of every handle.
- The **ID** is four hex digits (`3d04`). It is generated once and never changes. The ID of a removed entry is never used again; its line stays as a tombstone.
- The **handle** is `<scope>.<trm|col>.<slug>`, for example `demo.trm.okf-toml`. `trm` marks a term, `col` a collection. A rename changes the handle and keeps the ID.
- `handle#id` names an entry exactly. The ID decides; the slug is a hint.

Each word occurs once in a register, over all names, aliases and discouraged names, compared without case and by slug. A discouraged name (`--avoid`) finds the right term and warns.

### Statuses: draft and approved

A new term is a `draft`. `okf glossary set TERM status=approved` publishes it. There is no way back to `draft`, and no other status. An approved term needs approved parents. A draft is visible in its own project only: other projects never see it.

### Collections

A **collection** is a named group of terms with a presentation (`list` or `table`). It holds terms and other collections.

- **Nested:** a collection may hold collections. `okf glossary render` shows every term once, however it is reached, and the outermost collection sets the presentation.
- **Inherited:** `okf glossary assign COLLECTION TERM` stores the term only. Its descendants come with it, also those added later. To get fewer terms, assign the wanted children one by one.
- **Across registers:** a collection reference (`okf glossary reference b.col.core --name core-terms`) lets a project use the collection of another project. It shows the members of the origin and the own children of those terms.

A term never stores its collections. `okf glossary show` computes them.

### Glossary blocks in documents

A glossary block is a pair of markers in a Markdown document. The content between them is generated from a collection:

```markdown
<!-- okf:glossary demo.col.configuration -->
- **okf.toml** — The file `.okf.toml` of a root.
- **Root** — The catalogue directory a command works on.
<!-- /okf:glossary -->
```

- `okf glossary insert DOC COLLECTION` appends a block to a document. Only added lines change.
- `okf glossary update [DOC...]` regenerates every block from the current register. Text outside the markers stays byte for byte. A hand edit inside a block is overwritten.
- `okf glossary render COLLECTION` prints the content of a block, so you can check it before it enters a document.
- A marker inside a fenced code block is example text and is left alone.
- A document that changed since okf read it is not written; the verb exits 5.

### The three checks

`okf glossary validate [schema|data|docs]` runs three separate checks. A named check runs alone, so you know which part is wrong.

| Check | What it checks |
|---|---|
| `schema` | The definition: the schema extension file of the register and the `.okf.toml`. |
| `data` | The records: fields, words, parents, references, stale handles. |
| `docs` | The blocks in the documents: markers, handles, content. |

An error exits with code 4 (`non_conformant`). Warnings alone exit 0.

### The glossary view of the TUI

`L` (or `view: glossary` in the command center) shows the register as a tree: the own collections, the collection references and the node `Hierarchy (all terms)`. A collection lists its terms, and below each member its descendants, marked `inherited`. The `Preview` pane shows origin and write lock of a term. `f` steps the filter All, Own only, Referenced only; `/` searches. See [Terminal UI](/okf-cli/features/tui/) and the [`okf tui` reference](/okf-cli/reference/commands/tui/) for all keys.

`v` and `V` step through three layouts: a narrow tree beside wide cards, the cards alone, and a wide tree beside narrow cards. In the narrow tree a long name ends in `…`; the wide tree shows it whole. The node under the cursor stays selected.

The TUI edits through the same plans and writes as the CLI. The keys act on own entries only; a term of another project is read-only.

- An own term is edited in its cards: `s` Status and `n` Language-neutral open a value menu, `c` Summary and `d` Description the text box (`ctrl+e` hands the text to `$EDITOR`). Each choice saves at once as one `okf glossary set` with that field. A save that touches another register opens a confirmation box that lists those places: `enter` writes anyway, `esc` discards. Own-register warnings are written at once and named in the notice. An approved term has no status to move to, so its Status card has no key. No card key renames; a term of another register has no keys. The card keys stand in the card frames and in the help (`?`), not in the footer.
- `i` Aliases, `x` Avoid, `p` Parents, `o` Collections and `u` References open a line editor with one value per line (`name@lang`, `type=target`, a handle). A value holds no comma: the CLI splits list values at commas. `enter` saves changed values at once as one `okf glossary set` with that field; Collections edits the direct memberships and saves as `okf glossary unassign` and `assign`, all planned before the first write, so a refusal writes nothing and `esc` in the confirmation box discards every step. A failure while writing (the register changed, an I/O error) can leave earlier steps written; the notice then reads "Partly written: k of n steps". The Collections line of the card marks a membership through a nested collection, a parent or a collection reference as `(inherited)`. Unchanged values write nothing; `esc` discards.
- `R` renames a term or collection; the head card of the entry shows `(R)` when it acts. `O` opens the project of a foreign entry and shows `(O)` there. The footer does not change with the row under the cursor. The dialog asks for the name, then shows the new and the old handle and the files the rename rewrites. `enter` or `y` writes.
- `D` removes an entry. The dialog shows the plan and always asks first. When `impact` lists a use, it shows the refusal with every place and writes nothing; there is no force.
- After a card save, a rename or a remove writes, the tree is read again. This also holds when the register changed since the plan.
- `space` on a collection puts the empty pair `<!-- okf:glossary <handle> -->` and `<!-- /okf:glossary -->` of a collection into the buffer. The TUI has no document picker: place the pair in a document, then run `okf glossary update`.

### References between projects

A project uses a term of another project by reference, not by copy.

- `okf glossary reference TARGET` writes a pointer to the foreign term by ID. Reach `term` brings the term and those of its children that the own register references as well, in an unbroken chain; reach `subtree` brings the term and all its approved descendants, as the origin has them now.
- The **host mapping** says where each register lies on this machine: `[registers]` in `~/.config/okf/config.toml`, and `include = ["tem"]` in the `[register]` table of the root. A register without an entry is skipped with a note.
- The **origin is the authority.** A referenced term shows its full current entry, marked `[referenced from <scope>]`. There is no copy and no local override. A change happens in the origin project.
- A write in the origin (`set`, `rename`, `assign` and the other writes except `remove`) warns about what it changes in other projects. Those projects never block it.
- `okf glossary impact TARGET` lists every use of an entry on this host. `okf glossary remove` is the exception: it refuses while `impact` lists a use.
- After the origin renamed a term, the pointer still resolves by ID. `validate data` warns about the old handle; `okf glossary update` and `rename` heal it.

### Safe writes

Every write verb takes `--dry-run` and `--json`. The plan lists changes, refusals and findings; `applied` is true only after a real write. A refused plan exits 2 and writes nothing. A write changes only the lines it needs; every other line stays byte for byte.

## Limits

- Only Markdown documents (`.md`) hold glossary blocks.
- `impact` and `remove` look at this root and at the registers the host maps. Other roots and unmapped registers are named as not checked.
- The check `validate docs` reads the documents of the own root only; a subdirectory with its own `.okf.toml` is another catalogue and is not checked.

## Reference

- [`okf glossary`](/okf-cli/reference/commands/okf-glossary/)
- [`show`](/okf-cli/reference/commands/okf-glossary-show/), [`list`](/okf-cli/reference/commands/okf-glossary-list/), [`export`](/okf-cli/reference/commands/okf-glossary-export/), [`import`](/okf-cli/reference/commands/okf-glossary-import/)
- [`add`](/okf-cli/reference/commands/okf-glossary-add/), [`set`](/okf-cli/reference/commands/okf-glossary-set/), [`rename`](/okf-cli/reference/commands/okf-glossary-rename/), [`remove`](/okf-cli/reference/commands/okf-glossary-remove/)
- [`reference`](/okf-cli/reference/commands/okf-glossary-reference/), [`impact`](/okf-cli/reference/commands/okf-glossary-impact/)
- [`assign`](/okf-cli/reference/commands/okf-glossary-assign/), [`unassign`](/okf-cli/reference/commands/okf-glossary-unassign/), [`render`](/okf-cli/reference/commands/okf-glossary-render/)
- [`insert`](/okf-cli/reference/commands/okf-glossary-insert/), [`update`](/okf-cli/reference/commands/okf-glossary-update/)
- [`validate`](/okf-cli/reference/commands/okf-glossary-validate/)
