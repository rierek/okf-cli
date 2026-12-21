`okf glossary show NAME` finds an entry of the own register, and of the registers it includes, by its name, an alias, its handle or its ID. `handle#id` works too; the ID decides and the slug is a hint. It prints the handle, ID, status, summary, description, aliases, discouraged names, parents, typed references and the collections that hold the term. The text answer has a head line `<handle>#<id>  <kind>  [origin]`, a `## summary ##` section with name and summary, a `## description ##` section where the entry has one, and a `## Fields ##` section with aligned keys. On a terminal the status is coloured (Catppuccin Mocha: approved green, draft yellow, removed grey) unless `NO_COLOR` is set; a pipe and `--json` carry no escape sequence.

- The **collections** of a term are a computed view: `show` reads the members of the collections, nothing is stored at the term. A collection holds a term that is its member, a descendant of a member, or a term reached through a nested collection. A term of another register is held through the term reference the own register keeps to it.
- A **discouraged name** (`avoid`) finds the term that avoids it and warns.
- **Several hits** are all listed.
- The ID of a **removed** entry is reported as removed; its ID is never given out again.
- **No hit** exits 3. A root without a register, or a register file that does not exist yet, finds nothing and says so in a note.

## Cross-register lookup

A root includes other registers by scope name only: `include = ["tem", "softarch"]` in the `[register]` table of its `.okf.toml`. The user config `~/.config/okf/config.toml` says where each register lies on this host:

```toml
[registers]
tem = "~/dev/tem/b/register.jsonl"
softarch = "../softarch/register.jsonl"   # a relative path counts from the config file
```

- A **name, alias or discouraged name** finds the own entries and the entries the own register references (a term or collection reference), marked `[referenced from <scope>]`. Other terms of included registers stay out of view. `--available` adds them, marked `[available]`.
- An **ID** or a **handle** is exact and finds an entry in any available register. A bare ID that exists in several registers lists every hit with its scope.
- **`handle#id`** reads only the register named by the scope part of the handle; the ID decides and the slug is a hint. `softarch.trm.capability#9dc1`, the target of an own term reference, resolves in `softarch`.
- A register with **no entry** in the user config, or whose **file is missing** or unreadable, is skipped with a note and exit 0 (`skip register 'tem': no entry in okf.config.toml`); the other registers still answer.
- At a **KC root** the `.okf.toml` lists the published copies in `[register.copies]` with `scope = "path"` relative to the root (not the top-level `[published]` table, which is the write guard). The lookup reads exactly those copies, marked `[published]`, and ignores the host mapping, so a scope mapped to another file still reads the published state.

`--available` finds the unreferenced terms of two registers that both hold "Aktivität":

```text
$ okf glossary show Aktivität --available
2 hits:

ham.trm.aktivitaet#1b01  term  [own]
  ## summary ##
  Aktivität — What a person does (ham).

  ## Fields ##
  status: approved

tem.trm.aktivitaet#1b01  term  [available]
  ## summary ##
  Aktivität — What happens in a project (tem).

  ## Fields ##
  status: approved
```

## `--origin`

`--origin all|own|referenced` narrows the list; the default is `all`. `all` lists the own terms and the terms the own register references, each referenced term marked `[referenced from <scope>]` with the register of its origin (`c.trm.gamma#c001  term  [referenced from c]`). `referenced` lists only the referenced terms, `own` none of them. The filter changes the view only, never the origin or the write rights. The origin is the authoritative register, also through a chain: when register A references a term of B that references a term of C, `show` in A names C.

A term that is a `draft` in its register is listed in that register and in no other root, referenced or not, by name, ID or handle; `okf glossary set <term> status=approved` in the origin publishes it. A term of an included register that the own register does not reference is not found without `--available`.

A referenced term names the reference that brings it: `via reference <id> (reach term)` for the direct one, `via reference <id> (reach subtree, branch of <target>)` when it is reached only through the subtree of a term reference. `--json` gives `via` with `reference`, `reach` and `branch` for it.

## Example

```text
$ okf glossary show demo.trm.okf-toml
demo.trm.okf-toml#3d04  term  [own]
  ## summary ##
  okf.toml — The file `.okf.toml` of a root.

  ## Fields ##
  status:     draft
  parent:     demo.trm.root
  parent:     other.trm.capability#9dc1
  collection: demo.col.configuration
```

## JSON output

`--json` prints one envelope `{command, ok, data, warnings, next, error}`. `data.hits[]` holds `handle`, `id`, `kind`, `scope`, `origin` (`own`, `referenced`, `available` or `published`), `match` (how the query found the entry: `id`, `handle`, `name`, `alias` or `avoid`), the full `entry` as the register stores it, and for a term the `parents` and the `collections` that hold it, both as handles. `data.removed[]` holds `scope` and `id` of a removed entry. Notes (among them the skip notes) and the warning for a discouraged name go to `warnings`. With no hit `ok` is `false`, `error` is set and the exit code is 3.

```json
{"command": "glossary show", "ok": true, "data": {"hits": [{"handle": "demo.trm.okf-toml", "id": "3d04", "kind": "term", "scope": "demo", "origin": "own", "match": "handle", "entry": {"id": "3d04", "handle": "demo.trm.okf-toml", "kind": "term", "name": "okf.toml", "summary": "The file `.okf.toml` of a root.", "status": "draft", "parents": ["0a01", "2c03"]}, "parents": ["demo.trm.root", "other.trm.capability#9dc1"], "collections": ["demo.col.configuration"]}], "removed": []}, "warnings": [], "next": null, "error": null}
```
