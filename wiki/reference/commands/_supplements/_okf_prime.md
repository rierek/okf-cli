`okf prime` onboards an agent in one call. Its first line names the build and the spec version, the same line as `okf --version` (for example `okf-cli 0.3.0-dev (OKF spec 0.3)`). Then follow the usage guide, command directory, the `find` reference, the state of the catalogue and the bundle TOC. It takes no topic: `okf prime <topic>` is an unknown argument and exits non-zero.

## Project language

Where the root holds a glossary register (a `[register]` table in its `.okf.toml`), `prime` adds a part `Project language` after the catalogue state. The part takes at most 6 lines. It names the register, its scope and its file, and tells the agent to look a term up with `okf glossary show <name>` before it uses or coins one. It lists no term: terms come from the register only, `prime` derives none from Markdown, and it does not read the register file. A root without a register gets no part.

```text
## Project language

This root holds a glossary register: scope `okfcli`, file `registers/okfcli.jsonl`.
Look a term up before you use or coin one: `okf glossary show <name>`
(name, alias, handle or ID).
```

With `--json` the version line is the string `data.version`, and the part is the string `data.language`, next to `data.guide`, `data.commands`, `data.find`, `data.state` and `data.bundles`. A root without a register has no `language` key. The part appears with `--compact` and `--full` too.

A malformed `[register]` table does not stop `prime`: it prints no part, reports the problem as a note on stderr (a `warnings` entry with `--json`) and exits 0.
