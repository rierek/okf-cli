`okf glossary set TERM FIELD=VALUE [FIELD=VALUE ...]` changes fields of one term of the own register. TERM is a name, alias, handle or ID. All assignments make one write: the line of the term is replaced and every other line of the register file stays byte for byte as it was.

## Fields

- `summary`: the short definition; required, so an empty value is refused. More than three sentences are written with a warning that names the term (`validate data` reports it too).
- `description`: a longer explanation; an empty value removes it.
- `language_neutral`: `true` or `false`.
- `status`: only `approved`. It publishes a draft. An approved term needs approved parents.
- `aliases`, `avoid`, `references`, `parents`: list fields. The value is a comma-separated list and **replaces the list as a whole**; an empty value empties it. An alias is `NAME[@LANG]`, a reference `TYPE=TARGET` (the core types `documentation`, `architecture`, `code` and the types the schema extension of the register adds), a parent a name, alias, handle or ID of a term or term reference of this register.

Text is trimmed as `add` trims it.

## Refused fields

- `handle`, `kind` and `id` are system fields the CLI maintains.
- `name` changes only through `rename`.
- `status=draft` is refused for a draft and for an approved term: `draft` is a start value that `add` gives and no verb sets later. `status=deprecated` and every other value is refused; there is no status `deprecated` and no verb `deprecate`.
- A field of the schema extension of the register, except an enumeration field (see `enumeration fields`): `set` does not change other extension fields.
- Any other field is unknown.

## enumeration fields

`set TERM FIELD=VALUE` also writes an `enum` field of the schema extension (see `okf glossary validate`, `enumeration fields`). VALUE is the `<handle>#<id>` of a term below the origin term of the field; an empty value removes the field. `set` checks the value against the origin as it is now, and refuses (exit code 2, nothing written) a value that:

- is no child of the origin term (with `enum_depth = "descendants"`: no descendant), or names a term that was removed;
- is a draft of another register: a foreign draft is no allowed value;
- has a status that `enum_status` does not list;
- names a term of another register that the own register does not reference: run `okf glossary reference` first.

A register of the origin that is not on the host refuses the value too, since it cannot be checked.

## Other refusals

A TERM that names entries of several registers (an ID that two registers hold) is refused and every hit is listed. A term of another register, and an own term reference to one, is refused and names the origin register: a referenced term changes only there.

A word that another term holds is refused and names that term: a new alias or `avoid` entry (compared case-blind and by slug) that equals a name, alias or `avoid` entry of another term, or an `avoid` entry that equals the term's own name or alias. Words the term already holds are not checked again. A parent that is the term itself or descends from it (a cycle in the own register) is refused. A refused run writes nothing. A run that would write the values the term already has changes nothing and says so.

## Cross-register parents and cycles

`parents=` takes own terms, own term references and the handle of a foreign term that the own register references directly (stored as the ID of the term reference). A parent is refused when it descends from the term, also when the path runs through other registers: the check follows every parent link and every term reference over all registers available on the host, at a KC root over every published register (R42). A cycle that exists already elsewhere blocks no write and is reported by `okf glossary validate data`. A register the check could not enter is named in the warnings; an included register without a host mapping appears as `skip register '<scope>'`.

## Example

```text
$ okf glossary set pattern status=approved --dry-run
would change demo.trm.pattern#8d09  term  approved
--- a/b/register.jsonl
+++ b/b/register.jsonl
@@ -6,4 +6,4 @@
 {"id": "5f06", "kind": "removed"}
 {"id": "6a07", "handle": "demo.trm.groesse", "kind": "term", "name": "Größe", "language_neutral": true, "summary": "A size.", "status": "approved"}
 {"id": "7b08", "handle": "demo.trm.template", "kind": "term", "name": "Template", "aliases": [{"name": "Schablone"}], "summary": "A form to fill in.", "status": "approved"}
-{"id": "8d09", "handle": "demo.trm.pattern", "kind": "term", "name": "Pattern", "aliases": [{"name": "Schablone"}], "summary": "A form to follow.", "description": "Draft: not yet agreed.", "status": "draft"}
+{"id": "8d09", "handle": "demo.trm.pattern", "kind": "term", "name": "Pattern", "aliases": [{"name": "Schablone"}], "summary": "A form to follow.", "description": "Draft: not yet agreed.", "status": "approved"}
set: 1 would be changed
Next: okf glossary set pattern status=approved
```

## JSON output

`--json` prints the plan of the verb in the envelope `{command, ok, data, warnings, next, error}`, as `add` does: `data` holds `verb`, `scope`, `file`, `changes[]` (`op` is `replace`, `id` and the new `entry`), `refusals[]` (`message`, and `term` as `handle#id` when another term is in the way), `findings[]` (warnings of the write and of the check for dependent projects) and `applied`. A refused plan has `ok: false`, the refusals in `error.message` and exit code 2; `data` is the plan still. `--dry-run --json` has `applied: false`. Warnings go to `warnings` as well.

```json
{"command": "glossary set", "ok": false, "data": {"verb": "set", "scope": "demo", "file": "b/register.jsonl", "changes": [], "refusals": [{"message": "avoid entry \"base dir\" is taken: avoid entry \"base dir\" of demo.trm.root#0a01", "term": "demo.trm.root#0a01"}], "findings": [], "applied": false}, "warnings": [], "next": null, "error": {"kind": "invalid_input", "code": 2, "message": "avoid entry \"base dir\" is taken: avoid entry \"base dir\" of demo.trm.root#0a01"}}
```

## Dependent warnings

Before the write, the verb looks at the other registers the host gives (the registers the user config maps, `okf.config.toml`; at a KC root the published ones) and prints what the write does there, as `note:` lines on stderr (`warnings` of the envelope with `--json`). The write happens anyway and the exit code stays 0: a foreign project never blocks the origin. The last note, `dependent registers not checked: ...`, names what was not looked at: registers the host could not read, registers it does not map, and the documents of other roots. `--dry-run` prints the same notes. A write that changes nothing another register can see prints nothing.

`set` warns when the write changes the hierarchy (`parents`) or the status. The notes say what a dependent collection, collection reference or term reference no longer reaches or now reaches, and which enumeration value of another register is no longer allowed (`field part: o.trm.child#0002 is not a child of o.trm.root#0001`). `set TERM status=approved` shows what the approval publishes: the pointers of other registers that reach the term once it is visible (`b#b006 (reference, field target) reaches o.trm.leaf#0003 once it is approved`). Blocks in the documents of other roots that gain the term are not scanned; the not-checked note names them. Fields that only change text (`summary`, `description`, aliases) print nothing.
