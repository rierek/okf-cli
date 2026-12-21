`okf glossary validate [CHECK]` checks the own register in three separate parts, so you know whether the definition, the content or the documents are wrong. `CHECK` is one of `schema`, `data` and `docs`; without it all three run in this order. A named check runs alone: a fault of another part does not show.

- `schema` checks the definition: the project extension of the schema (below) and the `.okf.toml` of the root.
- `data` checks the records of the register.
- `docs` checks the glossary blocks in the documents of the root.

Every finding is two lines. The first, `<severity>: <problem>`, names the problem in plain words and holds the document, line or entry it concerns. The second, indented, starts with `fix:` and says what to do:

```text
error: the glossary block for collection demo.col.basics no longer matches the register (glossary-demo/language.md, line 11)
  fix: run okf glossary update to rewrite the block
validate: 1 error, 0 warnings
```

The output ends with a count line, `validate: 2 errors, 1 warning` (`validate schema: …` for a named check); the noun is singular for one (`1 error`, `1 warning`).

- An **error** makes the call exit with `non_conformant` (exit code 4).
- **Warnings** alone exit 0.
- Notes (no register declared, register file missing) go to stderr as `note:` lines and are no findings.

## Core schema and extension file

The core schema is a definition file shipped with the okf-cli (`go/internal/glossary/core-schema.toml`, embedded in the binary). It fixes the core fields of terms, collections, term references, collection references and tombstones, with the type of each field. Core field names are not configurable.

A register may add fields in an **extension file** that lies beside the register under the fixed name `<register>.schema.toml` (the register file `registers/okfcli.jsonl` takes `registers/okfcli.schema.toml`). The `.okf.toml` holds no entry for it: `validate schema` reads the file when it exists.

```toml
[term.fields]
owner = { type = "string" }
see   = { type = "pointer", scope = "register", target_kind = ["term"] }

[references]
types = ["decision"]   # reference types added to documentation, architecture, code
```

The rules of the file:

- Tables are `[term.fields]` and `[collection.fields]` (fields added to that kind) and `[references]` (`types`, lowercase names that are no core type). Any other table is an error.
- A field is an inline table with `type` and optional attributes. Types: `id`, `handle`, `string`, `text`, `bool`, `choice`, `enum`, `pointer`, `pointers`, `aliases`, `strings`, `references`. Attributes: `required`, `system`, `values`, `target_kind`, `scope`, `max_sentences`, `enum_from`, `enum_depth`, `enum_status`. An unknown type or attribute is an error. The types `id`, `handle`, `aliases` and `references` and the attribute `system` belong to core fields; an extension field may not use them. `target_kind` and `scope` belong to pointer fields.
- An extension **only adds fields.** A field named like a core field (a redefinition such as `status = {…}`, and equally a rename or a removal) is an error naming the field. The same holds for the name of a core field of another kind.
- `choice` and `references` fields declare `values`. A **pointer** field (`pointer`, `pointers`) declares `target_kind`, a non-empty list of `term`, `collection`, `termref`, `colref`, and `scope`: `register` (an ID of this register) or `foreign` (`<handle>#<id>`). Without either the field is an error.
- In `[references]`, `types` is the only key. A type that is a core type, or that is listed twice, is an error.
- A table without `fields` (`term = {}`), or with a `fields` that is no table, is an error.
- A file that is not valid TOML is one error and adds no field.

A bad extension file never changes the field set that `validate data` reads: every declared field stays in, with what could be read. Fields that the file lost altogether (for example in a misspelled table) would make the data look full of unknown fields, so while the extension has faults `validate data` does not report unknown fields and says so in a note.

## validate data

`validate data` checks the records of the register for the faults a hand edit can make. It reports one finding per fault, with the entry as handle (the ID when the entry has no name). It needs no extension file. It looks at other registers for enumeration fields (see `enumeration fields`) and for the hierarchy: cycles of parent links across the registers available on the host (the included ones, at a KC root the published ones) are reported. Pointers to other registers are checked for stale handles only (see Stale handles).

| Fault | Severity |
| --- | --- |
| A term or collection has no `name`, no `summary`, or another required field of its kind is missing (a tombstone has none besides `id` and `kind`; a collection holds `members`, an empty list `[]` for none, and no key is an error; an empty text counts as missing) | error |
| A `summary` has more than three sentences (a full stop, `!` or `?` before a space or at the end ends one) | warning |
| `status` is outside `draft` and `approved` | error |
| `status` is `deprecated` | error |
| An approved term has a draft parent in the same register (names both terms) | error |
| Two lines hold the same ID (names the ID and the lines) | error |
| A line takes the ID of a tombstone | error |
| An ID is not four hex digits | error |
| A pointer (`parents`, `members`, an extension pointer with `scope = "register"`) targets no entry of the register, or an entry of a kind its `target_kind` does not allow | error |
| A pointer targets a tombstone (reported as pointing to a removed entry); a tombstone that no pointer reaches gives no finding | error |
| An enumeration value breaks the rules of its field (see `enumeration fields`) | error |
| A field is known to neither the core schema nor the extension, or belongs to another kind (a `status` on a collection) | error |
| A choice field holds a value outside its `values`, or an extension field holds a value of the wrong type | error |
| A word occurs twice over the names, aliases and `avoid` entries of the terms, compared case-blind and by slug, whatever the language, within one term too (names both places) | error |
| The `parents` links hold a cycle (the message lists the terms of the cycle) | error |
| The `parents` links hold a cycle that runs through more than one available register | error |
| A reference has a type that is neither a core type (`documentation`, `architecture`, `code`) nor added by the extension | error |
| A reference has no target | error |
| A reference target is a path that does not exist, or one that leaves the root (`..`) | error |

A reference target with a scheme (`https://…`, `mailto:…`, any case) is not a path: it is never checked and no request is made. Any other target is a path; a part after `#` is ignored. A path with a leading slash is a catalogue path: it counts from the root when the root is a catalogue (it declares `[register.copies]`), else from the `root` of the user config; when neither exists the paths are not checked and a note says so. Any other path is a repository path and counts from the root.

A cycle across registers is one finding per group of terms that hold each other up, however entangled: the message gives one closed path and, when the group is larger, lists all its terms (`terms of different registers are part of a loop of parent links: a.trm.x#0001 -> b.trm.y#0002 -> a.trm.x#0001`). A cycle in the register does not block a write: the write verbs never run this check. Registers the hierarchy check could not read or enter are named in the notes (`skip register '<scope>'`, `hierarchy: register '<scope>' not checked`). When the registers around the own one cannot be opened at all (a malformed `[register] include` or `[register.copies]` entry, an unreadable user config), the checks across registers (hierarchy, enumeration values, stale handles) do not run. The findings of the own register stand and one more error finding names the reason, so the exit code is 4. A register that is only missing from the host mapping or has no file stays a note.

## Stale handles

`validate data` also checks the pointers of the own register to other registers: the `target` of term references and collection references and the extension fields with `scope = "foreign"` (`handle#id`). When the origin renamed an entry, the ID still finds it but the handle of the pointer is old. `validate data` prints one warning for each such pointer and names the current handle:

```text
warning: term reference 3333 (register.jsonl, line 3) has the field target pointing to another register by the handle orig.trm.old-name#aa11, but that entry is now called orig.trm.new-name#aa11
  fix: run okf glossary update to correct the handle
```

- A stale handle is a warning, never an error. `okf glossary update` and `okf glossary rename` replace it with the current handle.
- A register the host does not give is no finding. The pointers to it are not checked, and one note per register goes to stderr: `skip register 'orig': no entry in okf.config.toml`. A register that is mapped but missing or unreadable has its own `skip register` note.
- A pointer to an ID that the other register does not hold is not reported here.
- Two registers may hold the same name or the same ID: `validate data` reads the own register only and reports no duplicate across registers.

## enumeration fields

An `enum` field of the extension takes its values from the terms below an origin term, which may lie in another register. The field names the origin as `enum_from = "<handle>#<id>"`, the depth as `enum_depth` (`children`, the default, or `descendants`) and may filter by `enum_status` (`draft`, `approved`). A value is the `<handle>#<id>` of a term of the origin register.

```toml
[term.fields]
aos_part = { type = "enum", enum_from = "softarch.trm.aos#6b1b", enum_depth = "descendants", enum_status = ["approved"] }
```

`validate data` reads the origin as it is now, so a change in the origin register needs no change in this one. It reports as an error a value that:

- is no child of the origin (with `descendants`: no descendant). That covers a term that moved out of the subtree and a term that never was in it;
- names a term that was removed in the origin (the tombstone is named);
- is a draft of another register: a foreign draft is no allowed value, however it came into the register;
- has a status that `enum_status` does not list;
- names a term of another register that this register does not reference: add the reference with `okf glossary reference` and the value passes.

A term that is approved later is no finding for a value on it. When the register of the origin is not on the host, `validate data` writes a `note:` line and leaves the values of the field unchecked. If the origin term itself is removed or a foreign draft, every value is an error.

## Obsolete `.okf.toml` keys

The keys `sources` and `global` of a `[glossary.scopes.<name>]` table belonged to the former Markdown glossary and have no effect. `validate schema` reports each one that the `.okf.toml` still holds as one warning (`.okf.toml still has the old setting glossary.scopes.<name>.sources, which is no longer read`); other keys give no finding. Declare the register with `[register]` instead.

## validate docs

`validate docs` compares every glossary block in the Markdown documents of the root (`.md` only, the walk of `okf glossary update`) with the current render of its collection. A marker in a fenced code block is no block. A subdirectory with its own `.okf.toml` is another catalogue and is not checked. The message names the document and the line of the marker in brackets at its end (`(docs/stale.md, line 3)`). Nothing is written.

**`the glossary block <handle> names no collection of the register`**

- Severity: error
- When: the handle names no collection of the own register

**`the glossary block <handle> matches more than one entry of the register`**

- Severity: error
- When: the handle names more than one record

**`the glossary block <handle> names a <kind>, but a block shows a collection`**

- Severity: error
- When: the handle names a term, a term reference or another kind

**A damaged marker** (`the end marker of a glossary block has no start marker before it`, `the glossary block <handle> is never closed`, `this line looks like the start marker of a glossary block but is written wrongly`, and the same for the end marker)

- Severity: error
- When: a marker without partner, or a marker line that is no valid opening or closing marker

**`the glossary block for collection <handle> no longer matches the register`** (fix: `run okf glossary update to rewrite the block`)

- Severity: error
- When: the content of the block differs from the current render, for instance after a rename in the register or an edit by hand

**`the glossary block for collection <handle> shows names in "<lang>", but N terms have no alias in that language and appear in the language of the register: …`**

- Severity: warning
- When: the collection has `names_lang` and shown terms lack an alias in that language; one warning per block, listing the terms

A term with the flag `language_neutral` counts as translated and is left out of the language warning. A block that is out of date gets no second finding for the same fault; a block with a language warning that is up to date gets the warning only.

A block of a collection that needs a register the host does not give (a term reference into a register that is not included or not mapped) is skipped: it gets no finding, and a `note:` line on stderr names the document, the block and the register (`the glossary block demo.col.far (docs/far.md, line 3) was not checked: it needs register 'gone', which is not available on this host`, followed by an indented `fix:` line). An unavailable register never makes a block out of date.

Without a declared register the check reports nothing and the note about the missing declaration shows.

## JSON output

`--json` prints one envelope. `data.findings[]` holds `check`, `severity` (`error` or `warning`), `subject`, `message` (the problem line) and `fix` (the fix line); `data.count` holds `errors` and `warnings`. With an error `ok` is `false`, `error.kind` is `non_conformant` and `data` is still set; the exit code is 4. Notes go to `warnings` of the envelope.

```json
{"command": "glossary validate", "ok": false, "data": {"findings": [{"check": "schema", "severity": "error", "subject": "registers/okfcli.schema.toml", "message": "the schema extension registers/okfcli.schema.toml: field term.status redefines a field the register already has", "fix": "remove it; an extension only adds new fields, it never redefines, renames or removes one"}], "count": {"errors": 1, "warnings": 0}}, "warnings": [], "next": null, "error": {"kind": "non_conformant", "code": 4, "message": "non_conformant"}}
```
