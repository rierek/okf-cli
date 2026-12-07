---
title: "Known limitations"
description: "Open defects and limits of okf, by short ID, with effect and workaround."
---

Check an unexpected result against this list first. Each row names one open defect or limit, its effect and, where one exists, a workaround.

Checked on okf-cli 0.3.1, 2026-12-07.

## How to read an ID

`[abcd]` is the short ID of an item in the project tracker. The same ID appears in square brackets on the page that is affected. The list is maintained by hand.

## Open limitations

- [28w3] `okf install` is not tested on Windows and finds no command through `PATHEXT`. Workaround: register the MCP server and skill by hand.
- [cwyx] The frontmatter writer refuses shapes it cannot patch (lone CR, flow-mapping or null root, anchor/alias/tag on the edited value, comment in a flow list, other shapes, ctx edits, huge ctx positions, non-scalar keys); the former Python CLI wrote them. Exit 2 with `<path>: <reason>`, file untouched. Workaround: edit the file by hand.
- [n760] One refused file ends the whole run of `merge-tags`, `remove-tags`, `normalize-tags` and `migrate`, a dry run too. Workaround: repair or move the file, then rerun.
- [xhfi] The parser refuses frontmatter that the former Python CLI read (`\/` escape, unusual anchor names, empty keys, U+0085, U+2028, U+2029). Workaround: replace the character or form.
- [4752] Frontmatter is validated less strictly than in the former Python CLI (invalid tag values, merge-key misuse, impossible dates such as `2026-02-30`). Workaround: `okf check` and an external YAML linter.
- [6xot] A TOML integer above int64 in a config file aborts `okf check` and other commands that read the config. Workaround: remove the number.
- [lazz] `okf recent` prints UTC when `TZ` is a POSIX rule string. Workaround: set `TZ` to an IANA name.
- [3hfd] Cherokee text: case folding is not idempotent, so a heading in the other case is not found. Workaround: type the stored case.
- [qo6x] Timeouts limit the whole request, not each socket wait as in the former Python CLI. Workaround: retry.
- [6peo] After `rename --apply` of a canon owner, consumers keep the old path in the `> [!quote]` line and `sync-status` still says `synced`. Workaround: run `sync-update --apply`.

## Fixed

- [71rn] Homebrew formula was head-only and built from source. Fixed in 0.3.0: `brew install rierek/tap/okf-cli` installs the prebuilt binary and the agent skill.
- [zs6t] The README and the Homebrew formula named the old GitHub owner `xRiErOS`. Fixed in 0.3.0: README, formula and release URLs name `rierek`.
- [anrf] Inside a bundle, okf used the configured catalogue (or exited 3) unless `--root` was passed. Fixed in 0.3.1: the nearest bundle whose root `index.md` declares `okf_version` wins before the configured root.
- [irxe] `okf tags --validate` exits 4, help said 1. Fixed in 0.3.1: the help says exit 4.
- [vf2r] `ctx show`, `read`, `check`, `edit` exit 4 for a dead entry, help said 1. Fixed in 0.3.1: the help names exit 4 (and exit 2 for a failing editor).
- [fs8c] A blocked `install` plan exited 1 with a generic message. Fixed in 0.3.1: the message names each blocked or failed step.
- [oyw7] `okf --help` did not say that `--json` is a per-command flag. Fixed in 0.3.1: the top help says so.
- [gnnc] The docs claimed the help names `substring` as `find` provenance. Fixed in 0.3.1: the docs name `lexical`, as the output does.
- [sh4s] `merge-tags`, `remove-tags` and `normalize-tags` skipped a file whose frontmatter does not parse without naming it. Fixed in 0.3.1: an `unparseable` line names the file and the summary counts it.
- [dqq5] Release binaries were not run before upload. Fixed in 0.3.1: the release workflow runs the linux-amd64 binary before upload; CI smoke-tests the Windows build.
- [c0mc] No statement whether macOS binaries are signed or notarised. Fixed in 0.3.1: the installation page states they are not and shows how to remove the quarantine attribute.
