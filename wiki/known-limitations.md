---
title: "Known limitations"
description: "Open defects and limits of okf, by short ID, with effect and workaround."
---

Check an unexpected result against this list first. Each row names one open defect or limit, its effect and, where one exists, a workaround.

Checked on okf-cli 0.3.0, 2026-12-06.

## How to read an ID

`[abcd]` is the short ID of an item in the project tracker. The same ID appears in square brackets on the page that is affected. The list is maintained by hand.

## Open limitations

- [irxe] `okf tags --validate` exits 4, help says 1. Workaround: test for non-zero.
- [dqq5] Release binaries are not run before upload. Workaround: run the downloaded asset.
- [c0mc] No statement whether macOS binaries are signed or notarised.
- [vf2r] `ctx show`, `read`, `check`, `edit` exit 4 for a dead entry, help says 1. Workaround: test for non-zero.
- [fs8c] A blocked `install` plan exits 1 with a generic message. Workaround: read the plan, or use `--json`.
- [cwyx] The frontmatter writer refuses shapes it cannot patch (lone CR, flow-mapping or null root, anchor/alias/tag on the edited value, comment in a flow list, other shapes, ctx edits, huge ctx positions, non-scalar keys); the former Python CLI wrote them. Exit 2 with `<path>: <reason>`, file untouched. Workaround: edit the file by hand.
- [n760] One refused file ends the whole run of `merge-tags`, `remove-tags`, `normalize-tags` and `migrate`, a dry run too. Workaround: repair or move the file, then rerun.
- [xhfi] The parser refuses frontmatter that the former Python CLI read (`\/` escape, unusual anchor names, empty keys, U+0085, U+2028, U+2029). Workaround: replace the character or form.
- [4752] Frontmatter is validated less strictly than in the former Python CLI (invalid tag values, merge-key misuse, impossible dates such as `2026-02-30`). Workaround: `okf check` and an external YAML linter.
- [6xot] A TOML integer above int64 in a config file aborts `okf check` and other commands that read the config. Workaround: remove the number.
- [lazz] `okf recent` prints UTC when `TZ` is a POSIX rule string. Workaround: set `TZ` to an IANA name.
- [3hfd] Cherokee text: case folding is not idempotent, so a heading in the other case is not found. Workaround: type the stored case.
- [qo6x] Timeouts limit the whole request, not each socket wait as in the former Python CLI. Workaround: retry.
- [6peo] After `rename --apply` of a canon owner, consumers keep the old path in the `> [!quote]` line and `sync-status` still says `synced`. Workaround: run `sync-update --apply`.
- [gnnc] The substring fallback of `find` prints `provenance: lexical`, help says `substring`. Workaround: none needed, cosmetic.
- [oyw7] `okf --help` does not say that `--json` is a per-command flag. Workaround: see the command pages.
- [sh4s] `merge-tags`, `remove-tags` and `normalize-tags` skip a file whose frontmatter does not parse without naming it (`0 unparseable`). Workaround: run `okf check`, which reports the file.

## Fixed

- [71rn] Homebrew formula was head-only and built from source. Fixed in 0.3.0: `brew install rierek/tap/okf-cli` installs the prebuilt binary and the agent skill.
- [zs6t] The README and the Homebrew formula named the old GitHub owner `xRiErOS`. Fixed in 0.3.0: README, formula and release URLs name `rierek`.
