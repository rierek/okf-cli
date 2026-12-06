`okf glossary unassign COLLECTION TERM` removes the assignment of a term, term reference or collection from the collection. Only a direct member can be taken out; a term that is in the collection through a member parent leaves when the author takes the parent out. A term that another member still brings stays in the collection.

## Options

- `--dry-run`: list the terms that leave and the diff of the register file; write nothing.
- `--json`: print the plan in the envelope.

## Refusals

`unassign` exits non-zero and writes nothing when the collection or the term is none or several, and when the term is no direct member of the collection.

## Example

```text
$ okf glossary unassign demo.col.configuration Root --dry-run
would change demo.col.configuration#1b02  collection
  leaves: demo.trm.root
--- a/b/register.jsonl
+++ b/b/register.jsonl
@@ -1,5 +1,5 @@
 {"id": "0a01", "handle": "demo.trm.root", "kind": "term", "name": "Root", "aliases": [{"name": "catalogue root"}, {"name": "Wurzel", "lang": "de"}], "summary": "The catalogue directory a command works on.", "status": "approved", "avoid": ["base dir"], "references": [{"type": "documentation", "target": "/okf-cli/reference/configuration/"}], "aos_part": "other.trm.part#abcd"}
-{"id": "1b02", "handle": "demo.col.configuration", "kind": "collection", "name": "Configuration", "summary": "The files that wire a root.", "description": "One term, one collection.", "members": ["0a01", "3d04", "2c03", "ffff"], "form": "list"}
+{"id": "1b02", "handle": "demo.col.configuration", "kind": "collection", "name": "Configuration", "summary": "The files that wire a root.", "description": "One term, one collection.", "members": ["3d04", "2c03", "ffff"], "form": "list"}
 {"id": "2c03", "kind": "termref", "target": "other.trm.capability#9dc1", "reach": "term"}
 {"id": "3d04", "handle": "demo.trm.okf-toml", "kind": "term", "name": "okf.toml", "summary": "The file `.okf.toml` of a root.", "status": "draft", "parents": ["0a01", "2c03"]}
 {"id": "4e05", "handle": "demo.col.aos-methodology", "kind": "colref", "name": "AOS methodology", "target": "other.col.aos-methodology#d445"}
unassign: 1 would be changed
Next: okf glossary unassign demo.col.configuration Root
```

## JSON output

`--json` prints the plan of the verb in the envelope `{command, ok, data, warnings, next, error}`, as `okf glossary add` does, and in addition `terms[]` with the pointers of the terms that leave the collection (the handle, `handle#id` for a term reference); it is empty when nothing leaves.

## Dependent warnings

Before the write, the verb looks at the other registers the host gives (the registers the user config maps, `okf.config.toml`; at a KC root the published ones) and prints what the write does there, as `note:` lines on stderr (`warnings` of the envelope with `--json`). The write happens anyway and the exit code stays 0: a foreign project never blocks the origin. The last note, `dependent registers not checked: ...`, names what was not looked at: registers the host could not read, registers it does not map, and the documents of other roots. `--dry-run` prints the same notes. A write that changes nothing another register can see prints nothing.

`unassign` warns about the collection references and collections of other registers that no longer reach the term and its descendants (`b.col.oset#b003 no longer reaches o.trm.root#0001`).
