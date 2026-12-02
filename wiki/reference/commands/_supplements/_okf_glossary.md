`okf glossary` works on the glossary register of the root: one JSONL file per bundle that holds the terms and collections of a project, one record per line, sorted by ID. The register is the only source of terms. Markdown glossaries and other documents supply none, and a root without a register shows no glossary.

The root names its register in its `.okf.toml`:

```toml
[register]
scope = "okfcli"                  # the register name; the first part of every handle
file = "registers/okfcli.jsonl"   # path inside the root
```

Every entry has a short generated ID (`3d04`) and a handle `<scope>.<trm|col>.<slug>` (`okfcli.trm.okf-toml`). The scope is the register name of the root.

Verbs: `show`, `export`, `list`, `validate`, `add`, `set`, `assign`, `unassign`, `import`, `render`, `insert`, `update`.
