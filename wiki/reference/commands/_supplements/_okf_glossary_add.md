`okf glossary add --name NAME --summary TEXT` adds a term to the own register. The term gets status `draft`, a generated ID of four hex digits and the handle `<scope>.trm.<slug>`. The register file gains one line at its place in the ID order; every other line stays byte for byte as it was. The ID is unique in the register and never the ID of a removed entry.

The slug turns `ä`, `ö`, `ü`, `ß` into `ae`, `oe`, `ue`, `ss` and reduces every other character to ASCII (`--name Fähigkeit` gives `<scope>.trm.faehigkeit`).

## Options

- `--description TEXT`: a longer explanation.
- `--collection`: add a collection, see below. With it `--member`, `--form` and `--names-lang` apply.
- `--alias NAME[@LANG]`: another name; the text after the last `@` is the language when it looks like a language tag (`Funktion@de`). Repeatable.
- `--avoid WORD`: a discouraged name that finds this term. Repeatable.
- `--parent TERM`: the parent, by name, alias, handle or ID; it must be a term or term reference of this register. Repeatable.
- `--ref TYPE=TARGET`: a typed reference; the type is `documentation`, `architecture`, `code` or one that the schema extension of the register adds. Repeatable.
- `--status approved`: create the term as approved. An approved term needs approved parents.
- `--language-neutral`: the name is valid in all languages.
- `--dry-run`: print the plan and the diff of the register file; write nothing.

## `--collection`

`okf glossary add --collection --name NAME --summary TEXT` adds a collection instead of a term. The collection gets its own ID and the handle `<scope>.col.<slug>`. It defines its members and how it is presented; a term shows its collections only as a computed view (`okf glossary show`), so the register line of a term never changes when a collection takes it in. A collection holds terms and other collections, a term may be in several collections, and membership never makes a term the parent of another.

- `--member ENTRY`: a member, by name, alias, handle or ID of a term, term reference or collection of this register, or the handle of a foreign term the register references directly (as for `assign`). Repeatable. A member term brings all its descendants. Later members enter with `okf glossary assign`.
- `--form list|table`: how a document presents the collection; `list` is the default.
- `--names-lang LANG`: show the names in this language.
- `--description TEXT`: a longer explanation.

A collection name is unique among the collections of the register, compared by slug. `--alias`, `--avoid`, `--parent`, `--ref`, `--status` and `--language-neutral` belong to a term; `--member`, `--form` and `--names-lang` belong to a collection. `add` exits non-zero when a flag is used for the other kind.

## Cross-register parents

`--parent` also takes the handle (or `handle#id`) of a term of another register that the own register references directly with `okf glossary reference`. The new term stores the pointer to the term reference by ID, so it sits below the foreign term: a collection that holds the reference holds the new term too, and `okf glossary render` lists it. A foreign term that the register reaches only through the `subtree` of another reference, or does not reference at all, is refused with the way to go: reference it first. A parent never makes a cycle (R42); `add` writes a new term that has no children, so a cycle that exists already in other registers does not block it.

The registers the host does not give (an included register without an entry in `okf.config.toml`) are named in the warnings.

## Refusals

Every word of the register, compared case-blind and by slug, occurs once over the names, aliases and `avoid` entries of all its terms. `add` exits non-zero and names the term that holds the word when a name, alias or `avoid` entry repeats one. It refuses the same way when the term lists a word twice: an `avoid` entry that equals its name, an alias that equals its name, or one alias in two languages. The language does not matter. A missing name or summary, an unknown status, an unknown reference type and a parent that is none or several are refused too. A refused run writes nothing.

## Example

```text
$ okf glossary add --name Facet --summary "A named function area." --alias Facette@de --parent root --dry-run
would add demo.trm.facet#32cb  term  draft
--- a/b/register.jsonl
+++ b/b/register.jsonl
@@ -1,6 +1,7 @@
 {"id": "0a01", "handle": "demo.trm.root", "kind": "term", "name": "Root", "aliases": [{"name": "catalogue root"}, {"name": "Wurzel", "lang": "de"}], "summary": "The catalogue directory a command works on.", "status": "approved", "avoid": ["base dir"], "references": [{"type": "documentation", "target": "/okf-cli/reference/configuration/"}], "aos_part": "other.trm.part#abcd"}
 {"id": "1b02", "handle": "demo.col.configuration", "kind": "collection", "name": "Configuration", "summary": "The files that wire a root.", "description": "One term, one collection.", "members": ["0a01", "3d04", "2c03", "ffff"], "form": "list"}
 {"id": "2c03", "kind": "termref", "target": "other.trm.capability#9dc1", "reach": "term"}
+{"id": "32cb", "handle": "demo.trm.facet", "kind": "term", "name": "Facet", "aliases": [{"name": "Facette", "lang": "de"}], "summary": "A named function area.", "status": "draft", "parents": ["0a01"]}
 {"id": "3d04", "handle": "demo.trm.okf-toml", "kind": "term", "name": "okf.toml", "summary": "The file `.okf.toml` of a root.", "status": "draft", "parents": ["0a01", "2c03"]}
 {"id": "4e05", "handle": "demo.col.aos-methodology", "kind": "colref", "name": "AOS methodology", "target": "other.col.aos-methodology#d445"}
 {"id": "5f06", "kind": "removed"}
add: 1 would be added
Next: okf glossary add --name Facet --summary 'A named function area.' --alias Facette@de --parent root
```

## JSON output

`--json` prints the plan of the verb in the envelope `{command, ok, data, warnings, next, error}`: the plan is what the TUI shows for the same edit. `data` holds `verb`, `scope`, `file`, `changes[]` (`op`, `id` and the new `entry` as the register stores it), `refusals[]` (`message`, and `term` as `handle#id` when an existing term is in the way), `findings[]` of the check for dependent projects and `applied`. A refused plan has `ok: false`, the refusals in `error.message` and exit code 2; `data` is the plan still. `--dry-run --json` has `applied: false`.

```json
{"command": "glossary add", "ok": true, "data": {"verb": "add", "scope": "demo", "file": "b/register.jsonl", "changes": [{"op": "add", "id": "29de", "entry": {"id": "29de", "handle": "demo.trm.facet", "kind": "term", "name": "Facet", "summary": "A named function area.", "status": "draft"}}], "refusals": [], "findings": [], "applied": true}, "warnings": [], "next": "okf glossary validate", "error": null}
```

## Dependent warnings

Before the write, the verb looks at the other registers the host gives (the registers the user config maps, `okf.config.toml`; at a KC root the published ones) and prints what the write does there, as `note:` lines on stderr (`warnings` of the envelope with `--json`). The write happens anyway and the exit code stays 0: a foreign project never blocks the origin. The last note, `dependent registers not checked: ...`, names what was not looked at: registers the host could not read, registers it does not map, and the documents of other roots. `--dry-run` prints the same notes. A write that changes nothing another register can see prints nothing.

`add` warns only for a term with `--status approved` and a `--parent`: an approved child changes what the collections, collection references and subtree term references of other registers reach (`b.col.mine#b002 now reaches o.trm.newkid#78cd`). A draft is invisible to other registers, so a draft term and a collection print nothing.
