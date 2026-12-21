`okf glossary` works on the glossary register of the root: one JSONL file per bundle that holds the terms and collections of a project, one record per line, sorted by ID. The register is the only source of terms. Markdown glossaries and other documents supply none, and a root without a register shows no glossary.

The root names its register in its `.okf.toml`:

```toml
[register]
scope = "okfcli"                  # the register name; the first part of every handle
file = "registers/okfcli.jsonl"   # path inside the root
```

A KC root holds the registers of other projects as published copies. It lists them in `[register.copies]`, `scope = "path"` with the path relative to the root; the table needs no `[register]` scope or file of its own. This is not the top-level `[published]` table of the write guard: both may stand in one `.okf.toml`.

```toml
[register.copies]
tem = "published/tem.jsonl"
softarch = "published/softarch.jsonl"
```

Every entry has a short generated ID (`3d04`) and a handle `<scope>.<trm|col>.<slug>` (`okfcli.trm.okf-toml`). The scope is the register name of the root.

Verbs: `show`, `export`, `list`, `validate`, `add`, `set`, `assign`, `unassign`, `import`, `render`, `insert`, `update`.
