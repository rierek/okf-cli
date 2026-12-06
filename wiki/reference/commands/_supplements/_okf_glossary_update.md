`okf glossary update [DOC...]` regenerates the content of every glossary block in the given documents from the current state of the register, and heals the stale handles of the register (see below). Without a document it takes all Markdown documents of the root that hold a block.

- Marker lines and all text outside the markers stay byte for byte. Line endings stay as they were, CRLF included.
- A block is regenerated in full: a hand edit inside a block is overwritten without a message.
- A marker inside a fenced code block is example text and is left alone.
- A marker whose handle names no collection is an error: the block stays as it is, the other blocks of the file are still regenerated, and the command exits 2. So do a closing marker without an opening one, an opening marker without a closing one and a marker that is not of the form `<!-- okf:glossary HANDLE -->`.
- A block whose collection needs a register that the host does not give is skipped and reported as `skipped`; that is no error.
- No document is written if one of them changed since it was read: `update` then exits 5.
- A block that already holds the right content is reported as `unchanged`.

## Stale handles

After the origin of a term or collection renamed it, the own register still holds the old handle in `orig.trm.old-name#aa11`. The ID still finds the entry, so every pointer still resolves; `validate data` warns about each such pointer. `update` replaces the handle part of every pointer to another register with the current handle of the entry its ID finds there: the `target` of term references and collection references, and the extension fields with `scope = "foreign"`. The ID never changes; a pointer whose register the host does not give, or whose ID the origin no longer holds, stays as it is.

- Handles and blocks are healed in one step: the register and the documents are written together, or none of them (exit 5 on drift).
- The blocks show the renamed term, because the block content comes from the current state of the origin register.
- `update` writes only inside the own root: the register file of the root and its Markdown documents. The origin register is never written.
- `DOC` limits the blocks that are regenerated, not the healing of the register.

## Options

- `--dry-run`: print the diffs of the documents and of the register and write nothing.
- `--json`: print the answer in the envelope. After an error the envelope has `ok: false` and still carries the answer in `data`.

## Example

```text
$ okf glossary update
docs/guide.md:3  demo.col.configuration  updated
docs/old.md:4  demo.col.gone  error: the glossary block demo.col.gone names no collection of the register
update: 1 updated, 1 error
```

A stale handle adds one line before the blocks:

```text
healed 3333  target: orig.trm.old-name#aa11 to orig.trm.new-name#aa11
```

## JSON output

`data` holds `applied`, `healed[]` and `files[]`. `healed[]` lists the pointers that are replaced (`id` of the record, `field`, `from`, `to`). `files[]` lists each document that holds a marker, with `path`, `changed` and `blocks[]` (`line`, `handle`, `status`: `updated`, `unchanged`, `skipped` or `error`, and `message` for the last two).
