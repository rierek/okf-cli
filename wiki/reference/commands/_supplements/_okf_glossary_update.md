`okf glossary update [DOC...]` regenerates the content of every glossary block in the given documents from the current state of the register. Without a document it takes all Markdown documents of the root that hold a block.

- Marker lines and all text outside the markers stay byte for byte. Line endings stay as they were, CRLF included.
- A block is regenerated in full: a hand edit inside a block is overwritten without a message.
- A marker inside a fenced code block is example text and is left alone.
- A marker whose handle names no collection is an error: the block stays as it is, the other blocks of the file are still regenerated, and the command exits 2. So do a closing marker without an opening one, an opening marker without a closing one and a marker that is not of the form `<!-- okf:glossary HANDLE -->`.
- A block whose collection needs a register that the host does not give is skipped and reported as `skipped`; that is no error.
- No document is written if one of them changed since it was read: `update` then exits 5.
- A block that already holds the right content is reported as `unchanged`.

## Options

- `--dry-run`: print the diffs and write nothing.
- `--json`: print the answer in the envelope. After an error the envelope has `ok: false` and still carries the answer in `data`.

## Example

```text
$ okf glossary update
docs/guide.md:5  demo.col.configuration  updated
docs/old.md:3  demo.col.gone  error: marker "demo.col.gone" not resolvable to a collection
```

## JSON output

`data` holds `applied` and `files[]`: each document that holds a marker, with `path`, `changed` and `blocks[]` (`line`, `handle`, `status`: `updated`, `unchanged`, `skipped` or `error`, and `message` for the last two).
