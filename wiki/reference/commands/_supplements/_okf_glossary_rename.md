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
rename: 1 renamed, 2 rewritten
Next: okf glossary validate
```

## JSON output

`data` is the plan of the register (`verb`, `scope`, `file`, `changes[]`, `refusals[]`, `findings[]`, `applied`) with `id`, `old_handle`, `new_handle` and `files[]`, the paths of the extension file and the documents that change.

## Dependent warnings

Before the write, the verb looks at the other registers the host gives (the registers the user config maps, `okf.config.toml`; at a KC root the published ones) and prints what the write does there, as `note:` lines on stderr (`warnings` of the envelope with `--json`). The write happens anyway and the exit code stays 0: a foreign project never blocks the origin. The last note, `dependent registers not checked: ...`, names what was not looked at: registers the host could not read, registers it does not map, and the documents of other roots. `--dry-run` prints the same notes. A write that changes nothing another register can see prints nothing.

`rename` lists every pointer of another register that holds the old handle (`b#b001 (reference, field target) holds o.trm.root#0001, which the rename makes stale`): parents, members, reference targets, extension pointer fields, enumeration values and the `enum_from` of an extension file. The pointers still resolve by ID; `okf glossary update` in the dependent root heals them. A rename always prints the not-checked note, also when no register uses the term, because a dependent register the host does not map cannot be seen.
