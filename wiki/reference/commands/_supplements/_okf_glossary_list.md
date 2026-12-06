`okf glossary list` prints the project language as a compact index: an aligned table under the header `Term Reference  Term  Status`, one row per term with handle, name and status, and no description. An agent reads it once per session and fetches a full entry with `okf glossary show` only when it needs one.

- The **own terms** come first, drafts included, in the order of the register file (by ID).
- Then the terms of the included registers that the own register **references** (a term reference points at them). Their handle carries the scope of the register they come from.
- A **foreign draft** and a foreign term the own register does not reference are not listed; `okf glossary show --available` reaches the unreferenced ones.
- Collections, references and removed entries are no terms and are not listed.
- A root whose `.okf.toml` declares no `[register]` table is an error: nothing on stdout, the message on stderr, exit 3. A declared register whose file does not exist yet lists nothing and says so in a note.

## Example

```text
$ okf glossary list
Term Reference           Term        Status
ham.trm.aktivitaet       Aktivität   approved
ham.trm.cafe             Cafe        approved
softarch.trm.capability  Capability  approved
list: 3 terms
```

On a terminal the status is coloured (Catppuccin Mocha: approved green, draft yellow, removed grey) unless `NO_COLOR` is set. A pipe and `--json` carry no escape sequence.

## JSON output

`--json` prints one envelope `{command, ok, data, warnings, next, error}`. `data.terms[]` holds, for each term, `handle`, `id`, `name`, `aliases` (`name`, `lang`), `avoid` (discouraged names), `summary`, `status`, `scope` and `origin` (`own` or `referenced`). It holds no description and no reference.
