`okf glossary reference TARGET` lets the own register use a term of another register without copying it. It writes one entry of its own, a **term reference**: its own ID, the handle and ID of the target, a reach (`term` or `subtree`), and nothing else; there is no `summary` field. `show`, `render` and `update` resolve the entry to the current term of the origin each time, so a change in the origin shows in the referencing root and `git diff` of its register stays empty. A term reference allows no local override: `okf glossary set` refuses it and names the origin register.

`TARGET` is the handle, `handle#id`, name, alias or ID of a term or collection of an available register: the registers the root includes and the host maps. A term that its register has not approved cannot be found, so it cannot be referenced (a foreign draft is invisible, see `show`). A collection of another register gets a collection reference, see `--name`.

## Options

- `--reach term|subtree`: how much the reference brings, see below. Without it a new entry gets `term` and an existing one keeps its reach. Not valid for a collection.
- `--dry-run`: print the plan and the diff of the register file; write nothing.
- `--name NAME`: the name of a collection reference, see below. Not valid for a term.
- `--json`: print the plan in the envelope.

## `--name`

`okf glossary reference b.col.core --name core-terms` lets the own register use a collection of another register. It writes a **collection reference**: an entry with its own ID, its own `name` and the handle `<scope>.col.<slug of the name>`, pointing at the foreign collection by ID, and nothing else. The own handle is an address like the ID, not a copy of the foreign name: markers (`<!-- okf:glossary a.col.core-terms -->`), `assign` and `render` use it. A marker or `render` of the reference shows the members of the origin collection, nested collections resolved, without the drafts of the origin, plus the own children of every term that way reached (an own term below the term reference of a foreign member). The same collection can therefore differ per root: the origin root does not list the own children of another root.

Without `--name` the name of the foreign collection is the name. The name is fixed at creation: a foreign `rename` changes only the handle of the target, and markers keep resolving by the own handle. The verb run again for the same target accepts the default name or the stored one, writes nothing and exits 0; another name exits non-zero. Names are compared by slug, as handles are: `Core Terms` equals `core-terms`. A name whose handle another collection or collection reference of the own register already holds is refused.

A collection reference is a member that `okf glossary assign` accepts like a collection. The reference itself closes no cycle; the `assign` that would make an own collection hold a collection reference whose origin holds that collection back, across registers, is refused as a cycle and writes nothing. `okf glossary show` of a term names every collection and collection reference of the own register that shows the term.

## `--reach`

Reach `term` brings the term itself. A child of the term counts only when the own register references it as well: an edge between parent and child counts when both are referenced, so a chain with a gap brings nothing below the gap. The answer counts the terms the reference brings, the term and the referenced children below it in an unbroken chain.

Reach `subtree` brings the term and all its descendants in the current state of the origin: a child that the origin adds later is reached at once, and the register file of the referencing root stays unchanged (`git diff` is empty). A descendant that is a draft in its register is not reached. The answer counts the term and the descendants in view. `okf glossary show` names for a reached term the direct reference, else the branch that brings it: `via reference <id> (reach subtree, branch of <target>)`. A term reached only through a subtree cannot be the parent of an own term and cannot be assigned to a collection, by name or by handle: reference it first. References may overlap; at most one direct reference per target exists, compared by ID.

## Repeat and refusals

A target that the register already references, compared by ID, stays one entry: the verb exits 0 and prints the count again. It writes nothing unless `--reach` names another reach than the entry has; then it changes the reach of that one entry (`okf glossary reference <target> --reach term` turns a `subtree` reference back to `term`). `reference` exits non-zero and writes nothing when the target is none, when an ID or name is held by several registers (every hit is listed as `handle#id`), when it names an entry of the own register, or when it is neither a term nor a collection.

## Example

```text
$ okf glossary reference b.trm.alpha
added 54c8  termref  b.trm.alpha#1111
  the reference brings 1 term
  brings: b.trm.alpha
reference: 1 added
Next: okf glossary validate
```

```text
$ okf glossary reference 9001
term "9001" is ambiguous: a.trm.mine#9001, b.trm.dup#9001, c.trm.dup-two#9001
```

## JSON output

`--json` prints the plan in the envelope `{command, ok, data, warnings, next, error}`, as `okf glossary assign` does: `data` holds `verb`, `scope`, `file`, `changes[]` (`op` is `add`, `id` and the new `entry`), `terms[]` with the handles of the terms the reference brings, `refusals[]`, `findings[]` and `applied`. A refused plan has `ok: false` and exit code 2; `data` is the plan still.

```json
{"command": "glossary reference", "ok": true, "data": {"verb": "reference", "scope": "a", "file": "a.jsonl", "changes": [{"op": "add", "id": "511a", "entry": {"id": "511a", "kind": "termref", "target": "b.trm.alpha#1111", "reach": "term"}}], "terms": ["b.trm.alpha"], "refusals": [], "findings": [], "applied": false}, "warnings": [], "next": "okf glossary reference b.trm.alpha", "error": null}
```

## Dependent warnings

Before the write, the verb looks at the other registers the host gives (the registers the user config maps, `okf.config.toml`; at a KC root the published ones) and prints what the write does there, as `note:` lines on stderr (`warnings` of the envelope with `--json`). The write happens anyway and the exit code stays 0: a foreign project never blocks the origin. The last note, `dependent registers not checked: ...`, names what was not looked at: registers the host could not read, registers it does not map, and the documents of other roots. `--dry-run` prints the same notes. A write that changes nothing another register can see prints nothing.

`reference` warns when a changed `reach` of an existing term reference changes what the collections and collection references of other registers reach (`b.col.owide#b007 now reaches p.trm.pchild#0a02`). A new reference reaches nothing in other registers and prints nothing.
