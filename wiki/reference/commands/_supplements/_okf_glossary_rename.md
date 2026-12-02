`okf glossary rename TERM "NEW NAME"` gives a term or a collection of the own register a new name. The handle follows from the new slug (`demo.trm.capability` becomes `demo.trm.faehigkeit`); the ID never changes. TERM is a name, alias, handle or ID.

## What is rewritten

- The register: the `name` and the `handle` of the entry. Every `handle#id` that points to the entry through a pointer field of the schema extension of the register is rewritten to the new handle. The ID decides, so a stale handle in such a pointer is healed too.
- The schema extension file beside the register (`<register>.schema.toml`): every `handle#id` of the entry, as `enum_from` holds it.
- The Markdown documents (`.md`) of the own root: the handle in every block marker `<!-- okf:glossary HANDLE -->` that names the entry. A marker inside a fenced code block is example text and is left alone, as `update` leaves it.
- Stale foreign handles: every pointer of the own register to another register (the `target` of a term or collection reference, an extension field with `scope = "foreign"`) whose handle no longer matches the entry its ID finds there gets the current handle. See the section `Stale handles`.

Nothing else is written: no other register, no file that is not Markdown. The documents are the ones `update` walks: a nested root with its own `.okf.toml` inside the own root is walked like any other folder. Another register that points to the entry keeps the old handle and still finds the entry through the ID.

## Stale handles

When another register renamed an entry that the own register points to, the own register holds the old handle in `orig.trm.old-name#aa11`. `rename` heals every such pointer in the same write, in all records, not only in the renamed entry. The ID decides, as it does for `update`; a pointer whose register the host does not give, or whose ID that register does not hold, stays as it is. Only the own register is written: the other register is never changed. `okf glossary update` heals the same pointers without a rename.

## What is not rewritten

- No alias or `avoid` entry keeps the old name. Add one with `set` if readers still look for it.
- The content of a block keeps the old term name until `okf glossary update` runs. `rename` changes the marker line only.
- Pointers inside the own register are IDs (`parents`, `members`) and need no change.
- A text field (summary, description) that mentions the old name stays as written.
- The name of a collection reference or a term reference: its handle is an own address, fixed at creation. `rename` refuses them.

## Refusals

A new name that another term holds as name, alias or `avoid` entry, compared case-blind and by slug, is refused and names that term. A collection name whose slug another collection or collection reference holds is refused. A new name the term itself holds as alias or `avoid` entry is refused too (D101). The name the entry already has is refused. A change of case only (`Capability` to `capability`) is allowed; the handle stays. An unknown or ambiguous TERM is refused. A refused run exits 2 and writes nothing.

A TERM that names entries in several registers is refused as ambiguous and every hit is listed. This holds for a bare ID that the own register and another register both hold, and for a name that the own register and a referenced term share. Name the entry by `handle#id` to choose the one of the own register. Nothing is written.

The register, the extension and the documents are written in one step. If one of them changed since the plan was made, `rename` exits 5 and writes nothing.

## Options

- `--dry-run`: print the plan and the diffs and write nothing.
- `--json`: print the answer in the envelope. After a refusal the envelope has `ok: false` and still carries the plan in `data`.

## Example

```text
$ okf glossary rename demo.trm.capability "Fähigkeit"
renamed demo.trm.capability to demo.trm.faehigkeit#0a01
  rewrote the pointers of 0a02
  rewrote b/register.schema.toml
```

## JSON output

`data` is the plan of the register (`verb`, `scope`, `file`, `changes[]`, `refusals[]`, `findings[]`, `applied`) with `id`, `old_handle`, `new_handle` and `files[]`, the paths of the extension file and the documents that change.
