`okf glossary remove TARGET` takes a term, a collection, a term reference or a collection reference out of the own register. TARGET is a handle, `handle#id`, a name, an alias or an ID; a reference has no handle, so name it by its ID or by `scope#id`. The line of the entry becomes a tombstone, `{"id": "0a01", "kind": "removed"}`, and nothing else is written.

## Refusal

`remove` asks the same question as `okf glossary impact` and refuses while it lists a use. The refusal exits 2, writes nothing and names every place, one line per use:

```text
$ okf glossary remove demo.trm.capability
demo.trm.capability#0a01 is used: parent  demo  demo.trm.skill#0a02  field parents
demo.trm.capability#0a01 is used: reference  tem  tem#2222  field target
not checked: registers this host does not map in okf.config.toml: not known, not checked; documents of other roots: only the documents of this root are scanned
```

The places are:

- own children (`parents`), collection memberships (`members`), document blocks of the own root, enumeration values, enumeration fields of a schema extension that draw from the entry, and pointer fields;
- a collection that shows the term without holding it (inherited membership): a leaf under a member term stays until `set parents=` takes it out of the tree;
- term references and collection references in other registers on the host, and their own children;
- a term that another register reaches only through a `subtree` reference blocks only when that register uses it (own child, membership, block, enumeration value). Mere reach does not block.

Removing an own reference refuses while something in the own root runs through it: an own child under the foreign term, a membership, a document block or an enumeration value. An enumeration value on the foreign term counts as a use of the reference that makes the term visible. A use that stays in the own root without the reference does not block it.

A TARGET that names entries in several registers is refused and every hit is listed. A discouraged name (an `avoid` entry) is refused: it finds the term that holds it, which is the one to keep. An entry of another register is refused too; remove the reference of the own register instead.

## Not checked

The last line names what `remove` did not look at: registers the host does not map and documents of other roots. They never block: an entry without a listed use is removed. Their `validate` reports the broken pointer later. There is no force flag, and `--force` is an unknown option.

## Tombstones

The tombstone stays in the register for good; no verb purges it. The ID is never given out again: `add`, `import` and `reference` skip it, and `validate` flags a second record with the same ID. `show ID` and `show HANDLE#ID` report the entry as removed.

Move the uses first (`set`, `assign`, `unassign`). Enter the old name into the `avoid` list of the successor after the removal: while the old term exists it holds the name, and `set` refuses the entry and names the old term. The tombstone holds no name. `remove` rewrites no pointer and writes no `avoid` entry.

## Options

- `--dry-run`: print the plan and the diff and write nothing.
- `--json`: print the answer in the envelope. After a refusal the envelope has `ok: false` and still carries the plan in `data`.

## Example

```text
$ okf glossary remove demo.trm.capability
removed demo.trm.capability#0a01: the register keeps the tombstone {"id": "0a01", "kind": "removed"}
not checked: registers this host does not map in okf.config.toml: not known, not checked; documents of other roots: only the documents of this root are scanned
remove: 1 removed
Next: okf glossary validate
$ okf glossary show 0a01
demo:0a01  removed (tombstone): the entry left register demo; its ID is never given out again
```

## JSON output

`data` is the plan of the register (`verb`, `scope`, `file`, `changes[]`, `refusals[]`, `findings[]`, `applied`) with `impact`, the report of `okf glossary impact` that decided it: `target`, `uses[]` and `not_checked[]`. Each refusal carries the place in `message` and the using entry in `term`.
