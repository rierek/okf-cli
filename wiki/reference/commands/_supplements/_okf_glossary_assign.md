`okf glossary assign COLLECTION TERM` puts the term and all its descendants into the collection. Only the term itself is stored in the `members` of the collection; its descendants come by inheritance, so a child that is added to the term later is in the collection too. Inherited membership has no exceptions: to get fewer terms, assign the wanted children one by one.

`TERM` is a name, alias, handle or ID of a term, term reference or collection of this register. A collection may be a member of a collection: the nested collections are resolved, a term reached twice counts once (by ID) and the outermost collection sets the presentation (`form`, `names_lang`).

## Options

- `--dry-run`: list the terms that come along and the diff of the register file; write nothing.
- `--json`: print the plan in the envelope.

`assign` and `unassign` take, besides the entries of the register, the handle of a foreign term that the register references directly, or of a foreign collection that it references directly (a collection reference), which stands for that reference. The plan lists the term, the descendants its reference reaches (reach `subtree`, or the referenced children of reach `term`) and the own children below it.

## Refusals

`assign` exits non-zero and writes nothing when the collection or the term is none or several, when the term is already a member, and when the assignment would close a cycle of collections: `assign <outer> <inner>` where `<inner>` already holds `<outer>`.

## Example

```text
$ okf glossary assign demo.col.configuration Template --dry-run
would change demo.col.configuration#1b02  collection
  joins: demo.trm.template
dry run: the register file stays unchanged
--- a/b/register.jsonl
+++ b/b/register.jsonl
@@ -1,5 +1,5 @@
 {"id": "0a01", "handle": "demo.trm.root", "kind": "term", "name": "Root", "aliases": [{"name": "catalogue root"}, {"name": "Wurzel", "lang": "de"}], "summary": "The catalogue directory a command works on.", "status": "approved", "avoid": ["base dir"], "references": [{"type": "documentation", "target": "/okf-cli/reference/configuration/"}], "aos_part": "other.trm.part#abcd"}
-{"id": "1b02", "handle": "demo.col.configuration", "kind": "collection", "name": "Configuration", "summary": "The files that wire a root.", "description": "One term, one collection.", "members": ["0a01", "3d04", "2c03", "ffff"], "form": "list"}
+{"id": "1b02", "handle": "demo.col.configuration", "kind": "collection", "name": "Configuration", "summary": "The files that wire a root.", "description": "One term, one collection.", "members": ["0a01", "3d04", "2c03", "ffff", "7b08"], "form": "list"}
 {"id": "2c03", "kind": "termref", "target": "other.trm.capability#9dc1", "reach": "term"}
 {"id": "3d04", "handle": "demo.trm.okf-toml", "kind": "term", "name": "okf.toml", "summary": "The file `.okf.toml` of a root.", "status": "draft", "parents": ["0a01", "2c03"]}
 {"id": "4e05", "handle": "demo.col.aos-methodology", "kind": "colref", "name": "AOS methodology", "target": "other.col.aos-methodology#d445"}
```

## JSON output

`--json` prints the plan of the verb in the envelope `{command, ok, data, warnings, error}`, as `okf glossary add` does, and in addition `terms[]` with the pointers of the terms that come along (the handle, `handle#id` for a term reference); it is empty when nothing comes along. A term the collection held before is not listed. A refused plan has `ok: false` and exit code 2; `data` is the plan still.
