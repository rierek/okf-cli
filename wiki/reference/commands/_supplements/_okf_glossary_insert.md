`okf glossary insert DOC COLLECTION` appends a glossary block for a collection to the end of a document:

```markdown
<!-- okf:glossary demo.col.configuration -->
- **Root** — The catalogue directory a command works on.
<!-- /okf:glossary -->
```

The marker holds the handle of the collection and nothing else. The content is what `okf glossary render` prints. `okf glossary update` regenerates it later.

- `DOC` is a Markdown document (`.md`), given as a path relative to the root. A document that ends inside a fenced code block or an unclosed marker is refused: the block would not be a block there. The block follows a blank line, in the line endings of the document (CRLF stays CRLF).
- Every other byte of the document stays: `git diff` shows added lines only. If the document has no final newline, its last line gains one.
- The running text gets no marker. A document may hold several blocks; run `insert` again with another collection to add one.
- A collection whose terms come from a register that the host does not give is refused: its block would be incomplete.
- The document is written only if it did not change since it was read; otherwise `insert` exits 5 and writes nothing.

## Options

- `--dry-run`: print the diff and write nothing.
- `--json`: print the answer in the envelope.

## Example

```text
$ okf glossary insert docs/guide.md demo.col.configuration
docs/guide.md:5  demo.col.configuration  inserted
insert: 1 inserted
Next: okf glossary validate
```

## JSON output

`--json` prints one envelope `{command, ok, data, warnings, next, error}`. `data` holds `applied` and `files[]`: each with `path`, `changed` and `blocks[]` (`line`, `handle`, `status`).
