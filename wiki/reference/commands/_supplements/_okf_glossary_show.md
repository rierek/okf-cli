`okf glossary show NAME` finds an entry of the own register by its name, an alias, its handle or its ID. `handle#id` works too; the ID decides and the slug is a hint. It prints the handle, ID, status, summary, description, aliases, discouraged names, parents and typed references.

- A **discouraged name** (`avoid`) finds the term that avoids it and warns.
- **Several hits** are all listed.
- The ID of a **removed** entry is reported as removed; its ID is never given out again.
- **No hit** exits 3. A root without a register, or a register file that does not exist yet, finds nothing and says so in a note.

## Example

```text
$ okf glossary show demo.trm.okf-toml
demo.trm.okf-toml#3d04  term  [own]
  okf.toml — The file `.okf.toml` of a root.
  status: draft
  parent: demo.trm.root
  parent: other.trm.capability#9dc1
```

## JSON output

`--json` prints one envelope `{command, ok, data, warnings, error}`. `data.hits[]` holds `handle`, `id`, `kind`, `scope`, `origin`, `match` (how the query found the entry: `id`, `handle`, `name`, `alias` or `avoid`), the full `entry` as the register stores it, and for a term the `parents` as handles. `data.removed[]` holds `scope` and `id` of a removed entry. Notes and the warning for a discouraged name go to `warnings`. With no hit `ok` is `false`, `error` is set and the exit code is 3.

```json
{"command": "glossary show", "ok": true, "data": {"hits": [{"handle": "demo.trm.okf-toml", "id": "3d04", "kind": "term", "scope": "demo", "origin": "own", "match": "handle", "entry": {"id": "3d04", "handle": "demo.trm.okf-toml", "kind": "term", "name": "okf.toml", "summary": "The file `.okf.toml` of a root.", "status": "draft", "parents": ["0a01", "2c03"]}, "parents": ["demo.trm.root", "other.trm.capability#9dc1"]}], "removed": []}, "warnings": [], "error": null}
```
