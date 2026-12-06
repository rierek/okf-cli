`okf glossary render COLLECTION` prints the content a glossary block holds: exactly what `okf glossary insert` and `okf glossary update` write between the markers of a block for that collection. Use it to check a collection before it enters a document.

`COLLECTION` is a name, alias, handle or ID of a collection of the own register.

- The block shows the terms of the collection once each: its members, the descendants of an assigned term, and the members of nested collections. The outermost collection sets the presentation.
- `form` `list` gives one line `- **Name** — summary` per term; `form` `table` gives a table with the columns Term, Summary and Status.
- With `names_lang` a term shows its alias of that language; a term without one shows its name, which is in the language of the register.
- Terms are sorted by the shown name. Own drafts are shown. A draft of another register is never shown. A term of another register carries its scope: `**Name** _(scope)_`.
- If a term reference of the collection points into a register that the host does not give, those terms are missing: a note says so.

## Example

```text
$ okf glossary render demo.col.configuration
- **okf.toml** — The file `.okf.toml` of a root.
- **Root** — The catalogue directory a command works on.
```

## JSON output

`--json` prints one envelope `{command, ok, data, warnings, next, error}`. `data` holds `handle`, `id`, `content` (the text above) and `missing` (the scopes of registers the host does not give).
