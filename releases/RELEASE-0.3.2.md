# okf-cli 0.3.2 — glossary copies key, wider search, safer sync blocks

Release 0.3.2 is a patch release on OKF spec 0.3. Release page: <https://rierek.github.io/okf-cli/releases/v0-3-2/>.

## Why

0.3.1 read the published copies of a glossary from the top-level `[published]` table of `.okf.toml`. That table also guards write access to published bundles, so one key had two meanings. 0.3.2 gives the copies their own key, `[register.copies]`, and fixes the places where that split, the new search and the sync blocks fell short.

## What changes for you

- **Glossary copies moved to `[register.copies]`.** On a catalogue root the glossary now reads its published copies from `[register.copies]` in `.okf.toml`. It no longer reads the `.jsonl` entries of the top-level `[published]` table, and there is no fallback. An old entry is ignored; the glossary commands print a note that names `[register.copies]`, and a lookup that found a hit in 0.3.1 finds none until you move the entry. `[published]` keeps its meaning as the write guard.
- **Glossary verbs and the TUI work on a catalogue root with a write-guard `[published]` table.** Before, they failed there.
- **Two messages changed.** `no register declared: … declares no scope and file in [register]` and `skip register 'x': not in [register.copies]` name the key you need.
- **`okf find` searches more.** It also searches aliases, headings, the description and the folder path, with new weights. A query that equals a title or an alias as a whole phrase leads the list. Reference pages come before topic work; a `--where` on `type` turns this off, and the change can shift which search method owns the order. The `--help` text of `find` and the okf skill show `--where` examples by type.
- **An old search index is rebuilt on the first search after the upgrade,** with a note. Several searches that start together no longer collide on the rebuild. Run `okf build-index` once after the upgrade.
- **Sync markers quoted in code are plain text on a page that holds a synced block.** A sync marker (the `okf:sync` markers of the copy, not the `okf:canon` markers of the owner) inside a code fence or inline code is no longer read as a marker by `check` (`kc/sync/block`), by the sync commands, or when `rename` rewrites the source of a moved page. A block that would not read back as one block (a bare marker line or a code fence that never closes in the canon text) is refused by `sync-insert` and `sync-update`; `check` reports an unclosed fence on a page with sync markers. `sync-update` names the reason on the row of the block (`reason` in `--json`). A page with mixed line endings is left alone, and the note says to convert the line endings (for example to LF) and run the command again.
- **`migrate --mount` and `check --mount` accept a hull bundle whose `.okf.toml` holds only a glossary `[register]` table,** and still refuse a catalogue root.
- **`okf migrate` finds the topic root of a hull** when `topics/topics.md` has type `TopicIndex` (as well as `TopicAnchor`), so pages under `topics/` get the `@topics` actor rule.

## Known limits

- A sync marker on its own line inside a comment over several lines (`%%` or `<!-- -->`) is still read as a marker. On a page that already lost the end marker of a block, `sync-update --force` can then overwrite the text after it. A plain `sync-update` refuses.
- A canon end marker (`<!-- /okf:canon -->`) quoted in inline code of the owner page still ends the canon block. `sync-insert` and `sync-update` then copy a cut payload (the text up to the marker) and `sync-status` shows it as synced. No text outside the block is lost. 0.3.1 behaves the same. Quoted in a code fence (backticks or tildes), the marker still ends the canon block, but `sync-insert` and `sync-update` now refuse the cut payload and write nothing; 0.3.1 copied it.
- A page that `sync-update` skips because of mixed line endings is named in a note only: the command ends as if nothing was skipped, and `--json` has no row for the page.

## What is in this release

The glossary copies key moves to `[register.copies]`, `okf find` searches aliases, headings, descriptions and folder paths, an old search index rebuilds on its own, and sync blocks no longer misread markers quoted in code, as patch release 0.3.2 on spec 0.3.

## Upgrade notes

1. Run `brew update && brew upgrade okf-cli`, then check `okf --version` prints `okf-cli 0.3.2 (OKF spec 0.3)`. Upgrade every host that reads the catalogue before you edit `.okf.toml`: a 0.3.1 binary can fail on a config written for 0.3.2.
2. If `[published]` in `.okf.toml` holds glossary copies (entries whose value ends in `.jsonl`, for example `ham = "published/ham.jsonl"`), move them to `[register.copies]` with the same scope name and path:

   ```toml
   [register.copies]
   ham = "published/ham.jsonl"
   ```

   Entries that are source paths of a published bundle stay in `[published]`.
3. Run `okf build-index` once.
4. A script that parsed the two changed glossary messages must read the new texts.
