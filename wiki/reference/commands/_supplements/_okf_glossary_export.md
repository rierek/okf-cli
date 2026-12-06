`okf glossary export` prints the whole own register as one Markdown document. It starts with `# Register <scope>` and a line that counts terms, collections, term references and collection references. Then it lists every entry once, sorted by name:

- a **term** with handle, ID, status, summary, description, aliases, discouraged names, parents and typed references;
- a **collection** with handle, ID, presentation, summary, description and members;
- a **term reference** with its ID and the `handle#id` it points to, with its reach;
- a **collection reference** with its ID, name and the `handle#id` it points to.

A removed entry (tombstone) is not listed. The export is the register only: it takes no other Markdown glossary into account. There is no other export format.

`--out FILE` writes the Markdown to FILE and prints one line `wrote FILE`. A root whose `.okf.toml` declares no `[register]` table is an error: nothing on stdout, the message on stderr, exit 3. A declared register whose file does not exist yet exports an empty register and says so in a note.

## Cross-register parents

A term reference that stands as a parent of an own term shows as the `handle#id` of its target. When that target is a foreign term in status `draft`, the parent line is left out, in the Markdown and in `--json` (`parents`): a draft is invisible outside its register. The register file keeps the pointer; the draft stays out of the view only, and `okf glossary show` leaves it out of `parent:` the same way.

## Example

```text
$ okf glossary export
# Register demo

5 terms, 1 collections, 1 term references, 1 collection references.

## Terms

### okf.toml

`demo.trm.okf-toml` · `3d04` · draft

The file `.okf.toml` of a root.

- parent: demo.trm.root
- parent: other.trm.capability#9dc1
…
```

## JSON output

`--json` prints one envelope `{command, ok, data, warnings, next, error}`. `data` holds `scope`, `counts` (`terms`, `collections`, `term_references`, `collection_references`) and `entries[]`: terms, collections, term references and collection references in the order of the Markdown. Each entry holds `handle`, `id`, `kind`, the full `entry` as the register stores it, and for a term the `parents` as handles. With `--out` the file is written too.
