`okf glossary validate [CHECK]` checks the own register in three separate parts, so you know whether the definition, the content or the documents are wrong. `CHECK` is one of `schema`, `data` and `docs`; without it all three run in this order. A named check runs alone: a fault of another part does not show.

- `schema` checks the definition: the project extension of the schema (below) and the `.okf.toml` of the root.
- `data` checks the records of the register.
- `docs` checks the glossary blocks in the documents of the root.

Every finding is one line `<severity>: <check>: <entry or document>: <message>`. The output ends with a count line, `validate: 2 errors, 1 warnings` (`validate schema: …` for a named check).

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
- A field is an inline table with `type` and optional attributes. Types: `id`, `handle`, `string`, `text`, `bool`, `choice`, `enum`, `pointer`, `pointers`, `aliases`, `strings`, `references`. Attributes: `required`, `system`, `values`, `target_kind`, `scope`, `max_sentences`, `enum_from`, `enum_depth`, `enum_status`. An unknown type or attribute is an error.
- An extension **only adds fields.** A field named like a core field (a redefinition such as `status = {…}`, and equally a rename or a removal) is an error naming the field. The same holds for the name of a core field of another kind.
- `choice` and `references` fields declare `values`. A **pointer** field (`pointer`, `pointers`) declares `target_kind`, a non-empty list of `term`, `collection`, `termref`, `colref`; without it the field is an error. `scope` is `register` (an ID of this register) or `foreign` (`<handle>#<id>`).
- A file that is not valid TOML is one error and adds no field.

A bad extension file never changes what `validate data` reports: the data check reads the same field set as with a good file, every declared field included.

## Obsolete `.okf.toml` keys

The keys `sources`, `global` and the table `scopes` of the `[glossary]` table belonged to the former Markdown glossary and have no effect. `validate schema` reports each one that the `.okf.toml` still holds as one warning (`glossary.sources: obsolete key …`); other keys of the table give no finding. Declare the register with `[register]` instead.

## JSON output

`--json` prints one envelope. `data.findings[]` holds `check`, `severity` (`error` or `warning`), `subject` and `message`; `data.count` holds `errors` and `warnings`. With an error `ok` is `false`, `error.kind` is `non_conformant` and `data` is still set; the exit code is 4. Notes go to `warnings` of the envelope.

```json
{"command": "glossary validate", "ok": false, "data": {"findings": [{"check": "schema", "severity": "error", "subject": "registers/okfcli.schema.toml", "message": "term.status: redefines a core field; an extension only adds fields, never redefines, renames or removes one"}], "count": {"errors": 1, "warnings": 0}}, "warnings": [], "error": {"kind": "non_conformant", "code": 4, "message": "non_conformant"}}
```
