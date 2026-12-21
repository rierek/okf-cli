---
title: "okf tui: terminal UI"
description: "okf tui opens a keyboard-first terminal UI on the catalogue root: search with result list and preview pane, keys, the [tui] settings and how to open it as a herdr popup."
---

# `okf tui`

`okf tui` opens a keyboard-first terminal UI on the catalogue. Look and keys follow `lif tui`. `okf tui --help` names the settings, the state file and the environment variables the TUI reads.

:::note
This page describes the search screen, the filters, the editor, the index dots, the session buffer, the hand-off of the buffer and maintenance tasks.
:::

See [Terminal UI](/okf-cli/features/tui/) for a tour with recordings that show every key.

## Start

```text
okf [--root ROOT | --global] tui
```

`okf tui` takes the catalogue root exactly as `okf find` does, see [Configuration](/okf-cli/reference/configuration/): `--root`, then `--global`, then the nearest catalogue above the current directory, then the nearest bundle above it that declares `okf_version`, then `root` of `~/.config/okf/config.toml`.

- `okf tui` without `--root` opens the root `okf find` would use from the same directory.
- `okf --root <dir> tui` opens `<dir>`.
- With no root at all, `okf tui` prints the message of `okf find` and exits with code 3. The TUI does not start.

The TUI starts on the search screen. The header shows the selected root, with ` +N` when N more roots are selected (see [Root](#root)). The query field has the focus: it sits in a rounded frame titled `Query`, teal while it has the focus. Every pane shows its title on its top border: `Query`, `Results`, `Preview`, `Buffer`, `Note`.

## Search

The search runs without a query: the list shows every concept of the selected roots, sorted by title, at most 50. Type a query and the search runs after a pause of 150 ms, lexically (no embedding call). `enter` searches hybrid: it is `okf find <query> --limit 50` on each selected root, run in the same process, with the semantic arm and its embedding call as for `okf find`.

The title of the result list names the kind of search the hits answer and the cut: `Results · lexical` after typing, `Results · semantic` after `enter`, plain `Results` for the list without a query, and ` · 50 of <total>` at the end when the list is cut, for example `Results · semantic · 50 of 120`. A missing semantic index shows as a warning toast, as for `okf find`.

- The search runs in the background. The TUI keeps reacting to keys and shows a spinner and `searching` at the right end of the query row until the answer arrives.
- After `enter` the focus moves to the result list. Press `/` to edit the query again. A new search replaces the list. The answer of an older search never replaces a newer one.
- The warnings `okf find` prints as `note:` lines on stderr (an absent or stale index, a skipped semantic arm) show as a toast, each text once per session. The note that the semantic arm owns the ranking does not show; the `Provenance` card of each hit says it.
- A search without a hit says `No hits for "<query>".` in the list area.

The result list shows the title of every hit; type and bundle stand in the preview. The `Preview` pane at the right shows the focused hit as read-only cards, laid out as the glossary preview:

- a head card `Title · Bundle` with the type as a badge in its top border;
- two rows of two cards: `Tier` and `Status`, then `Stale` and `Provenance` (`lexical` or `semantic`); a missing `status` shows `-`. The stale flag is `no`, `yes` or `malformed` (a `stale_after` that is no timestamp). A deprecated status shows in the warning colour; a deprecated hit carries a `[deprecated]` badge in the result and buffer lists. In a narrow pane the cards of a row stack;
- the card `Superseded by` with the target, when `superseded_by` is set, and the card `Verified` with `before the last change`, when every `verified` event is older than `generated.at`;
- the cards `Tags` (from the frontmatter), `Root` (only while several roots are selected: the root that holds the hit), `Path` (the absolute path `<root>/<path>.md`, which identifies the hit) and `Description`;
- the card `Marker`, only for a glossary marker or term entry in the buffer.

The preview shows no snippet and no table of contents: open a relevant hit in the editor with `e`.

A value that is missing shows as `-`. The buffer view shows the same preview for the entry under the cursor.

`v` cycles the layout of every view: list and preview side by side (split), the preview alone, the wide list (list 65 %); `V` cycles back. `pgup` and `pgdn` page a preview pane that is taller than the screen. A change of layout keeps the focus in a region that is still shown.

## Filters

Below the query field a bar of six boxes narrows the search: **Root**, **Bundle**, **Type**, **Tag**, **Status** and **Tier**. You never write `--where` syntax. An empty box shows `(any)`. A box with values shows them (`<first> +N` when several), so the active filters are always on screen.

Press `f` to focus the bar, or step into it with `tab`. `tab` and `shift+tab` walk through the fields and leave the bar behind the last or before the first field; `←`/`→` do the same without leaving it. `enter` opens the menu of the focused field. `esc` leaves the bar.

### Value menus

The menus of Bundle, Type, Tag, Status and Tier are multi-select, and they filter as you type. A query line `/ ▏` always stands above the values, with the hint `type to filter` while it is empty.

| Key | In a value menu |
|---|---|
| printable keys | Type into the query, `/`, `x`, `j` and `k` too. The menu lists only the values that match it. |
| `backspace` | Delete the last letter of the query. |
| `↑`/`↓`, `shift+tab`/`tab` | Move the cursor. |
| `space`, `enter` | Select or deselect the value under the cursor. |
| `ctrl+x` | Clear every filter. |
| `esc` | Clear the query; on an empty query, close the menu. |

A value matches when the letters of the query appear in it in order, case ignored, so long Bundle and Tag lists shrink to what you look for. A search that already ran starts again when the menu closes and the choice changed, so the list always shows the chosen filters. Before the first search the choice waits and applies to it.

The box is as wide as its longest value, up to 72 cells (and never wider than the terminal); a value or a query that is wider than the box ends in `…`. The hint line of each menu reads `space/enter toggle · ctrl+x clear · esc clear/close`.

The menus list only values that exist in the selected roots; with several roots they list the union:

- Bundle: the bundles `okf find` searches (the one named by `bundle` in `.okf.toml`, if set).
- Type: the types registered in the roots' `TYPES.md` and the types their concepts use.
- Tag: the tags the concepts use.
- Status: `draft`, `stable`, `deprecated`, then every other `status` value the concepts hold, as written. Tier: `unverified`, `machine-confirmed`, `human-reviewed`; these three are the same in every root.

### How the choice becomes a filter

The TUI builds a `--where` expression and compiles it with the compiler of [`--where`](/okf-cli/reference/where-filter/):

- A bundle `B` is `path ~ B/`.
- Values of one field are joined with `or`; different fields are joined with `and`.

Bundle `handbook` and type `Runbook` give the hits of `okf find <query> --where "path ~ handbook/ and type = Runbook"`. The types `Recipe` and `Runbook` give `(type = Recipe or type = Runbook)`.

`X` outside the query field clears all values of all fields at once and keeps the root.

### Root

The header and the Root box show the first selected root, with ` +N` when N more roots are selected; in a narrow box the path is cut at its start and ` +N` stays. `enter` on the Root box opens the root menu. It lists the selected roots, the root of `~/.config/okf/config.toml` and every root you used in earlier sessions, most recent first. Each row carries a box: `[x]` for a selected root, `[ ]` for the others.

| Key | In the root menu |
|---|---|
| printable keys | On a root row: type a query that narrows the root list, as in the value menus. |
| `↑`/`↓`, `shift+tab`/`tab` | Move the cursor over the roots and the path field below them. |
| `space`, `enter` | On a root row: select or deselect the root. The only selected root stays selected. |
| `enter` | In the path field: add the typed path to the list and select it; the menu stays open. |
| `esc` | Clear the query; on an empty query, close the menu and switch to the selection. |

In the path field every key is text, `space` and `/` too; `~` and relative paths work as for `--root`. A path that is not a directory, or holds no catalogue (`.okf.toml`, or `SPEC.md` and `TYPES.md`), is refused: it stays off, the menu stays open and a red message shows the reason. Trying to deselect the only selected root shows `One root stays selected`.

When the menu closes with another selection, the TUI drops the query, the filters and the list of the old roots, rechecks the index dots and lists the concepts of the new roots.

- Search, the Tags and Types views and the buffer use every selected root. A concept two roots share (a nested or linked root) shows once.
- The hits of several roots are mixed into one list by rank: the first hit of each root in selection order, then the second, and so on. A list without a query is sorted by title. The preview names the root of a hit in the `Root` card.
- A root that cannot be read or searched shows as a warning while another root answers, once per session; only when every root fails is it an error.
- The index dots and the refresh act on every selected root; a dot shows the worst state of the roots.
- The glossary, the jump into a source project and every write use the first selected root. A maintenance task names the root that holds the hit.
- The selection is not kept across sessions. A new start opens the root `okf tui` finds, alone.

The TUI remembers a root when it starts on it or switches to a selection that holds it. The list is in `tui.json` in `$XDG_STATE_HOME/okf/` (`~/.local/state/okf/` when the variable is unset), at most 20 roots. It is a state file of the TUI, outside every catalogue and outside the user config, which the TUI never writes.

## Open a hit in the editor

`e` on a focused hit opens its file in the editor and suspends the TUI. When the editor exits, the TUI comes back with the same root, query, hit list, order and focus, and reads that one hit again from disk: the preview pane shows the changed type, description, tags and status. If the editor exits with an error, the TUI shows a red message and keeps the session. If the file is gone afterwards, the row stays and a red message says so.

The editor is the first of these that is set:

1. the `editor` key of `[tui]` in the user config;
2. `$VISUAL`;
3. `$EDITOR`;
4. `vi`.

A value may carry arguments, for example `code --wait`. The file name is appended as the last argument.

## Session buffer

The session buffer collects hits across searches and roots, so that you can carry a curated selection through the session. It lives only as long as the TUI runs.

- `space` on the focused hit adds it to the buffer; a second `space` removes it. A buffered hit carries a `◆` in the result list. The header shows the number of entries as `buffer N`.
- A file is one entry. The identity is the absolute path with symlinks resolved, so the same file found by a later search, or under another spelling of the root (a symlink, a trailing slash), shows as buffered and is never added twice.
- The buffer keeps its entries across new searches, and across a change of the root. Every entry keeps a snapshot of title, absolute path, type, bundle, tags, description, provenance, tier, stale flag, status and `superseded_by`, so it survives a root change. Editing a buffered hit with `e` refreshes its snapshot.
- `n` opens a text area for the note of the focused hit. A hit that is not buffered yet joins the buffer when you save a note that is not empty. `enter` saves, `ctrl+j` or `alt+enter` starts a new line, `esc` cancels, `ctrl+e` opens the text in the editor and puts the edited text back into the text area when the editor exits. Saving an empty note removes the note and keeps the entry.
- `B` opens the buffer view. It lists the entries in the order they were added, each with title, type, bundle and a `✎` marker when the entry has a note. At the right, the `Preview` pane shows the entry under the cursor as the search screen shows a hit: type, bundle, tags, provenance, tier, stale flag, the root (several roots selected), the absolute path and the description. Below, the `Note` pane shows only the note of that entry, or `No note, press n to write one.` when it has none. The path does not appear in the `Note` pane.
- In the buffer view: `j`/`k` move (the preview scrolls back to the top), `pgup` and `pgdn` page a preview that is taller than its pane, `x` removes the entry under the cursor, `n` writes its note, `C` clears the whole buffer after a red confirm dialog (`enter` or `y` clears, `esc` or `n` keeps the buffer), and `esc` goes back to the search.

## Hand-off

`A` hands the buffer to an agent, `y` copies it to the clipboard. Both work in every view outside the text fields, which type the letters. An empty buffer sends and copies nothing; a message says so.

The text is Markdown, one block per entry in buffer order, under the header `Fundstellen aus okf (<n>)`:

```markdown
Fundstellen aus okf (2)

## Deploy runbook
@/home/me/Knowledge-Catalogue/handbook/ops/deploy.md
type: runbook · bundle: handbook · tags: ops, deploy
Steps to roll out a release.

## Notes

check the rollback step first

## Incident review
@/home/me/Knowledge-Catalogue/handbook/ops/incident.md
type: note · bundle: handbook
```

- The line under the path holds type, bundle and tags; a field the entry lacks is left out, so is the description line.
- The note stands verbatim under a `## Notes` heading after a blank line. An entry without a note has no Notes heading.
- The path is absolute (`@<path>`), so an agent opens the file from any directory. A glossary marker entry has no file: it has no `@` line, and the two marker lines stand where the description would.

`A` picks the target from what herdr reports:

1. The pane under the popup (`HERDR_ACTIVE_PANE_ID`) runs an agent: the text goes into that pane, **without Enter**, the pane gets the focus, and the TUI exits. A `working` agent gets the text too.
2. The pane under the popup runs no agent: a picker lists the agents of `herdr agent list` with agent, status, title and directory; the agents of the current workspace come first. `↑`/`↓` choose, `enter` sends (text, focus, exit as above), `esc` closes the picker. Agents in state `blocked` wait at an approval or question dialog: the picker shows them grey and `enter` on one sends nothing. The same holds for a `blocked` agent under the popup: it is not sent to, and the picker opens.
3. herdr lists no agent, or the TUI runs outside herdr (no `HERDR_ACTIVE_PANE_ID` and no `HERDR_PANE_ID`): the text goes to the clipboard, the message `no agent found – copied to clipboard` shows, and the TUI stays open.

When herdr fails to take the text, an error message shows and the TUI stays open with its buffer.

The clipboard is set by an OSC 52 escape sequence (also inside tmux and screen) and, where `pbcopy`, `wl-copy`, `xclip` or `xsel` exists, by that tool.

## Maintenance tasks

Press `t` on a focused hit in the result list to record a maintenance task about that concept in your own tracker, without leaving the TUI. A text area opens: the first line is the title, the rest is the body. `enter` saves, `ctrl+j` or `alt+enter` starts a new line, `esc` cancels, `ctrl+e` edits the text in the editor. A text without a title is refused with a message and the box stays open.

The tracker is the `[tui.tracker]` table of the user config; the section `[tui.tracker]` under Settings below describes the two kinds (`command` and `file`), the `OKF_TASK_*` variables and examples. Without a valid `[tui.tracker]`, `t` opens no text area and says what is wrong and which config file to change.

- Saving runs in the background; the TUI keeps reacting to keys. A blue message reports the result: the first stdout line of the command, or the file that got the line.
- Root, query, result list, focus and buffer stay as they were, and you are on the same hit afterwards. A task never enters the session buffer.
- The `file` kind appends one Obsidian Tasks line, then the body as lines indented by two blanks; blank body lines are dropped: `- [ ] <title> [<bundle>/<id>](<absolute path>) ➕ <YYYY-MM-DD>`. A body line that starts like a task (`- [ ]`, `* [x]`, `1. [ ]`) gets its `[` escaped (`- \[ ]`), so one save is one task. A path with a blank or a parenthesis stands in `<...>` in the link.
- If the command exits non-zero, a red message shows its stderr (shortened to 400 characters) and the text area opens again with the text you wrote, so `enter` retries. `esc` drops the text. If another overlay is open when the failure arrives (a note box, the help, a second task box), it stays as it is; the red message names the failed task and you write it again.

## Keys

Inside the query field the letter keys type, so `q` and `?` are text there; the header names `ctrl+k` for the command center, where `show: help` is one of the entries. Press `esc` to clear the field and leave it, then the global keys work.

| Key | Action |
|---|---|
| `ctrl+k` | Command center, from every view, also inside the query field. See below. |
| `?` | Help overlay, generated from the key map. Outside the query field; the command center has `show: help` everywhere. |
| `q` | Quit. A dialog asks first: `enter` or `y` quits, `esc` or `n` cancels. |
| `ctrl+c` | Quit at once, without a dialog, from every state. |
| `tab`, `shift+tab` | Move the focus to the next or previous part of the screen. |
| `S`, `L`, `T`, `Y`, `B` | Switch to Search, Glossary, Tags, Types or Buffer from any view. Inert in text and filter fields. There is no key to go back; use the `esc` ladder. |
| `enter` | In the query field: search hybrid. |
| `j`, `k`, `↓`, `↑` | In the result list: focus the next or previous hit. |
| `g`, `G` | In the result list: first or last hit. |
| `e` | In the result list: open the focused hit in the editor. |
| `t` | In the result list: record a maintenance task on the focused hit in the tracker. |
| `space` | In the result list and in the glossary tree: add the focused hit, glossary term or collection marker to the buffer, or remove it. |
| `n` | In the result list and in the buffer view: write the note of the focused hit or entry. |
| `A` | In every view: hand the buffer to an agent pane, else to the clipboard. |
| `y` | In every view: copy the buffer to the clipboard. |
| `x`, `C` | In the buffer view: remove the entry, or clear the buffer after a confirm dialog. |
| `enter`, `ctrl+j`/`alt+enter`, `ctrl+e` | In a text box: save, new line, edit the text in the editor. `esc` cancels. |
| `v`, `V` | Next or previous layout: split, detail only, wide list. Every view. |
| `pgup`, `pgdn` | Page the `Preview` pane. |
| `/` | Focus the query field. |
| `f` | Focus the filter bar, on its root field. Outside the query field only. |
| `←`/`h`, `→`/`l` | In the filter bar: previous or next field. |
| `enter` | In the filter bar: open the menu of the focused field. |
| `space`, `enter` | In a value menu or the root menu: select or deselect the value or root under the cursor. |
| printable keys | In a value menu or the root menu: type a query that narrows the list. |
| `ctrl+x` | In a value menu: clear every filter. |
| `X` | Clear every filter but the root. Outside the query field only. |
| `r` | Choose the index to refresh: `l` lexical, `s` semantic, `r` both. Outside the query field only. |
| `esc` | Walk back one step: clear the query field and leave it, leave the filter bar, go from detail to list, clear query and filters, leave the view. At the search root it does nothing but dismiss a sticky message. Close an overlay. |

A sticky message shows `esc: dismiss` and stays until you press `esc`.

One overlay is open at a time and takes every key until it closes. The help overlay scrolls with `↑`/`↓`/`pgup`/`pgdn`, and `/` searches it.

## Command center

`ctrl+k` opens a floating list of every action of the key map and every view, named `<verb>: <object>` (`add: note`, `add: task`, `view: buffer`, `view: types`, `view: tags`, `refresh: index`, `copy: buffer`, `send: buffer`, `show: help`, `app: quit`, ...). The key of an action stands at the right of its row. Type to filter fuzzily (the letters of the filter must appear in the name in order), `↑`/`↓` select, `enter` runs the entry, `esc` or `ctrl+k` closes the list. An open overlay keeps `ctrl+k`: no second overlay opens on top of it.

An entry runs what its key runs, wherever the focus was: `add: note` opens the note box of the focused hit, `show: help` opens the help. An entry that needs a hit says so in a message when there is none; the buffer-view entries `remove: entry` and `clear: buffer` say that they work in the buffer view. The glossary entries `rename: entry`, and `remove: register entry` press `R` and `D` and say that they work in the glossary view when it is not open; like the keys, they act only on the entry under the cursor.

The command center lists only the commands that apply in the current view, so `view: …` leaves out the open view and `edit: hit` is absent when the search has no hit.

## Tags and Types views

`T` opens the Tags view, `Y` the Types view, from any view. Both have a query box, a list and a preview, in the layouts of every view.

- The list shows `tag  count` (Tags, most used first) or `name  count  description` (Types, from `TYPES.md`, read as `okf info` reads it). A type in use that `TYPES.md` lacks reads `(not in TYPES.md)`; a type with no concept has count 0. The preview titled `Concepts · <value>` lists the concepts with the value under the cursor; for a type it starts with the description.
- `/` focuses the query box. Every change narrows the list live: a case-ignored substring match with `*` and `?`.
- `enter` sets exactly that value as the filter of its field in the search (other fields stay) and goes to the search, with the focus on the list. A value the filter cannot express shows `Cannot filter by <value>` and stays in the view.
- `space` does nothing here; select several values in the filter menu of the search.
- `esc` follows the ladder: query box, preview to list, clear the query, back to the search.

## Glossary view

`view: glossary` in the command center opens the register of the root as a tree, read in process by the same code as `okf glossary` (the TUI runs no `okf` command). The tree has one root, the own project, with these children in order: the own collections, the collection references, and the node `Hierarchy (all terms)`.

- A collection lists its nested collections and collection references, then its terms: the members, and below each member its descendants, dimmed and marked `inherited`. A term reference stands at its place as the term it points at, tagged with the origin project (`[ext] referenced`), and the own children of that term stand below it.
- A collection reference lists the terms its origin collection brings, nested by their parents, members plain and descendants `inherited`. Its detail names the project the reference finally ends in and the write lock; a project the host does not give is a line `register X is not available`.
- `Hierarchy (all terms)` holds every own term and term reference by its parents, so a term in no collection is found there. At a KC root it lists the published terms; `okf glossary list` shows only the own register and refuses a root without one.
- The `Preview` pane of a term shows its origin and, for a term of another project, the write lock (read-only: change it in the project it belongs to). Its own parents stand apart from the collections that hold it. A term that only a collection reference brings is `available`, as `okf glossary show` calls it; only a term reference makes it `referenced`.
- There is no root node for an included project, and no work list of the old model (no candidate, usage or undiscussed list, no status filter).

| Key | Action |
| --- | --- |
| `j`/`k`, `g`/`G` | Move the cursor, jump to the first or last row. |
| `enter` | Open or close the node under the cursor; on a node without children it does nothing. |
| `→`/`l`, `←`/`h` | Open the node. Close it; on a leaf or a closed node it does nothing. |
| `f` | Focus the filter bar with the fields `Show` (All, Own only, Referenced only) and `Registers` (all registers, only with `Show: All`). `←`/`→` move between the fields, `enter` opens the value menu, `esc` leaves the bar. |
| `X` | Reset `Show` and `Registers` to their defaults. |
| `/` | Focus the query field of the view; it filters live, `esc` clears it, `tab` leaves it. |
| `R` | Rename the own entry: name field, plan, confirm; the head card shows `(R)` when it acts. |
| `O` | Open the source project of a foreign entry; the head card shows `(O)` when it acts. |
| `D` | Remove the own entry under the cursor: the plan, then confirm, or the refusal with every place. |
| `s`, `n` | Own term: set Status (draft term only) or Language-neutral in a value menu; saves at once. |
| `c`, `d` | Own term: edit Summary or Description in the text box; `enter` saves at once. |
| `i`, `x`, `u` | Own term: edit Aliases, Avoid or References in the line editor; `enter` saves at once. |
| `p`, `o` | Own term: edit Parents or Collections (Relations card) in the line editor; `enter` saves at once. |
| `space` | Put the term, or the marker pair of the collection or collection reference under the cursor, into the buffer; again removes it. |
| `pgup`, `pgdn` | Page the `Preview` pane. |
| `v`, `V` | Next or previous layout: split, detail only, wide list; as in every view. The cursor stays on its node. |
| `esc` | Walk the ladder: clear the query field, then the query, then back to the previous view (the search, or the jump origin). |

- `all registers` lists the terms of included projects that the own project does not reference, as `available` under `Hierarchy (all terms)`. A foreign draft never shows.
- **Edit in the cards**: an own term shows its keys in the card frames, `s` Status and `n` Language-neutral in the bottom frame (cards of fixed height, with a dropdown arrow `▾`), `c` Summary and `d` Description in the top frame (cards whose height follows the content). Part of, membership and the head card have no key, and a term of another register has none (write lock). `s` and `n` open a value menu: `↑`/`↓` move, `enter` saves the choice, `esc` closes; the status menu offers only what `set` takes (a draft can become approved). An approved term has no status to move to: its Status card shows no `(s)` and no `▾`, and `s` does nothing. `c` and `d` open the text box, which keeps line breaks: `enter` saves, `ctrl+j` starts a new line, `ctrl+e` hands the text to `$EDITOR`, `esc` drops it. Each save is one `okf glossary set` with that one field, the same plan and write as the CLI; no key renames. A save that breaks something in another register opens a confirmation box that lists those places: `enter` writes anyway, `esc` discards. A warning of the own register is written at once and named in the notice; a refusal writes nothing and shows its reasons.
- **Line editor** (`i` Aliases, `x` Avoid, `p` Parents, `o` Collections, `u` References): the text box with one value per line, in the syntax of the CLI: an alias as `name@lang`, a reference as `type=target`, a parent or collection as its pointer (the handle, or `handle#id` of the term a term reference points at; a name or alias works too). Add, change or delete lines; blank lines are dropped. A value holds no comma: the CLI splits list values at commas, so a comma in a line makes two values. `enter` saves changed values at once as one `okf glossary set <term> <field>=<v1>, <v2>`, the same plan as the CLI; unchanged values write nothing. `esc` discards. Collections is no field of `set`, and its editor, titled `direct memberships`, lists and changes the direct memberships only (the Collections line of the Relations card marks a membership through a nested collection, a parent or a collection reference with ` (inherited)`, in plain text): the lines are compared by collection (a name and a handle of the same collection are equal, a collection named twice counts once); each dropped collection is one `okf glossary unassign`, each new one an `okf glossary assign`, in that order. All of them are planned before the first write: a refusal in any step writes nothing, and the findings of every step stand in one confirmation box, where `esc` discards them all. A failure while writing (the register changed, an I/O error) can leave earlier steps written; the notice then reads "Partly written: k of n steps". A refused value shows its reasons and writes nothing; a change that breaks another register opens the confirmation box. The keys stand only in the frames (Aliases and Avoid in the bottom frame, `(p) (o)` of Relations and `(u)` of References in the top frame); the footer leaves them out, and the help overlay (`?`) lists them. Only Status and Language-neutral, which open a value menu, show the dropdown arrow `▾`.
- **Rename** (`R`): the dialog asks for the new name, filled with the current one. `enter` shows the plan of `okf glossary rename`: the new and the old handle (the ID stays) and the files the rename rewrites, the register and every document or schema extension of the root that holds the old handle. `enter` or `y` writes it, the same changes as `okf glossary rename <entry> <name>`; `esc` or `n` goes back to the name field and `esc` there closes the dialog. A name the core refuses (a name another term holds, a collection slug in use) shows its reasons and writes nothing. The dialog plans on `enter`, not per keystroke, because the plan reads every Markdown file of the root.
- **Remove** (`D`): the dialog shows the plan of `okf glossary remove` and always asks before it writes: `enter` or `y` leaves the tombstone `{id, kind: removed}` in the register, `esc` or `n` writes nothing. While `impact` lists a use of the entry (a child, a membership, a document block, a reference in another project), the dialog shows the refusal instead, with every place and what was not checked, and nothing is written; there is no force. `↑`/`↓` scroll a long list.
- After a card save, a rename or a remove writes, the tree is read again, and the cursor keeps its row. This also holds when the register changed since the plan (the core then writes nothing and a message says so).
- **Marker** (`space`): the collection under the cursor puts its empty marker pair, `<!-- okf:glossary <handle> -->` and `<!-- /okf:glossary -->`, into the buffer as an entry without a file. The TUI offers no document picker: place the pair in a Markdown document, from the buffer (`y`, `A`) or by hand, then run `okf glossary update`, which fills the block with what `okf glossary render <collection>` prints. A second `space` on the same collection removes the entry. `space` on a term puts the term, as `handle#id` with name and summary, into the buffer as an entry of type `glossary term`.
- `R` and `D` act on entries of the own project only (`R` on a term or collection, `D` on any own entry); the head card shows `(R)` only there and `(O)` on a foreign entry, the footer never changes with the row, and the core still decides.
- The query field of the glossary view is its own; the search screen keeps its text. The query applies live and keeps the terms whose name, alias or summary holds the text, and the ones `okf glossary show` finds for it (ID, handle, discouraged name). `esc` clears it first, then leaves the view.

## Index dots and refresh

The right part of the header shows two labelled dots, one for the lexical (FTS) index and one for the semantic index. The TUI checks both in the background when it starts and when the root selection changes; with several roots a dot shows the worst state of the roots (red over yellow over green); the dots appear within moments and never block input.

| Dot | Lexical index | Semantic index |
|---|---|---|
| green | current | every concept embedded |
| yellow | stale: the catalogue changed since the build | partial: some concepts have no current embedding |
| red | absent | absent |
| grey | not checked yet | unavailable: the variable named in `key_env` of `[embedding]` is not set |

A half-filled dot (`◐`) means a check or a refresh of that index is running; it keeps its colour until the result is in. The dots are half filled from the start until the first check returns. Choosing an index while its check or refresh is running starts nothing and shows a message; choose it again when the dot is full.

Press `r` outside the query field. The dialog `Refresh index` asks which index to refresh; `esc` cancels.

| Key | Refreshes |
|---|---|
| `l` | The lexical index, rebuilt at once as `okf build-index` does. |
| `s` | The semantic index: embeds the concepts without a current one, as `okf build-semantic-index` does. |
| `r` | Both: the lexical index, then the semantic one. |

A new lexical index keeps the choice of the current one (with or without topics). Before the semantic step a dialog names the number of concepts and sends nothing to the embedding endpoint until you confirm with `enter` or `y`; `esc` or `n` skips it. With nothing to embed the message reads `Indexes current`. Without the variable named in `key_env` the dialog shows the `s` line greyed, `s` shows a warning that names the variable, and `r` ends after the lexical step with a sticky warning that names it. With several roots selected, each step runs on every root in turn and stops at the first failure.

Both refreshes run in the background. A message reports the end and the dot is checked again, so it turns green on success. If a refresh fails, the dot keeps its colour and a red message shows the error; `esc` outside the query field dismisses it.

## Settings: `[tui]`

The TUI reads the `[tui]` table of `~/.config/okf/config.toml`, the same file as `root`:

```toml title="~/.config/okf/config.toml"
[tui]
editor = "nvim"     # editor command; empty: $VISUAL, then $EDITOR, then vi
theme  = "mocha"    # latte, frappe, macchiato or mocha (default mocha)
accent = "#cba6f7"  # #rrggbb for cursor and header; empty: the theme's accent
```

An invalid section does not stop the TUI. The TUI starts with the default settings and shows a red message that names the config file and the reason, for example an unknown theme, an accent that is not `#rrggbb`, or a value of the wrong type. Press `esc` outside the query field to dismiss it. A popup closes when the program exits, so an error on stderr would vanish before you read it; this is why the message is part of the screen.

A terminal with 256 colours shows every coloured tone of the theme in its own hue: red stays red. Grey tones (text, borders, backgrounds) may turn grey. A root path that is too long for the header shows its end behind `…`, so the header stays one line. The root menu lists a directory once, even if the config and the state file spell it differently (for example `/tmp/x` and `/private/tmp/x`).

### `[tui.tracker]`: where maintenance tasks go

The sub-table `[tui.tracker]` names the tracker that receives maintenance tasks (see Maintenance tasks above). The TUI has no code for a specific tracker. There are two kinds:

```toml title="~/.config/okf/config.toml"
[tui.tracker]
kind    = "command"                    # "command" or "file"
command = "lif create -t task -- \"$OKF_TASK_TITLE\""   # kind "command": a shell command line
# file  = "~/vault/Tasks/okf.md"       # kind "file": absolute path, a leading ~ is expanded
```

- `kind = "command"` needs `command`. The TUI runs it as `sh -c <command>` with the task in environment variables and does not change the string. It never puts task text into the command line; quote the variables in the command (`"$OKF_TASK_TITLE"`), so the shell expands them as plain values.
- `kind = "file"` needs `file`: an absolute path, or a path that starts with `~` or `~name` (the home directory of that account). Other path forms are refused, because the TUI's working directory is not a stable base. The TUI creates the file and its folder when they are absent.

The TUI reads `[tui.tracker]` when you press `t`, so you can change it without a restart. A missing table, a missing or unknown `kind`, an empty `command` or `file`, a relative `file` and a config file that does not parse each give a red message that names the problem and the config path. The TUI opens no text area and records nothing then.

| Variable | Value |
|---|---|
| `OKF_TASK_TITLE` | The first line of the text. |
| `OKF_TASK_BODY` | The rest of the text, surrounding blank lines removed; may be empty. |
| `OKF_TASK_PATH` | The absolute path of the hit's file. |
| `OKF_TASK_REF` | The hit reference `<bundle>/<id>`, without `.md`. |
| `OKF_TASK_ROOT` | The selected root that holds the hit. |

The environment of the TUI passes on as well. The command runs without a terminal on stdin; it must not ask questions. Its first stdout line shows in the toast. A non-zero exit shows stderr (the exit status when stderr is empty) in a red message, and the text area opens again.

Examples. The tests cover both kinds with fake commands and files. The examples for lif, the Todoist CLI and Memos call real tools that the tests do not run; they are examples, untested here. Adapt them to your setup.

```toml title="lif (example, not run by the tests)"
# Needs a lif store in the catalogue (`lif init` there). `cd` finds it from any working directory.
[tui.tracker]
kind    = "command"
command = '''cd "$OKF_TASK_ROOT" && lif create -t task --tag maintenance -d "$(printf '%s\n\nConcept: %s\n%s' "$OKF_TASK_BODY" "$OKF_TASK_REF" "$OKF_TASK_PATH")" -- "$OKF_TASK_TITLE"'''
```

```toml title="Todoist CLI (example, not run by the tests)"
# sachaos/todoist; other Todoist CLIs take different arguments.
[tui.tracker]
kind    = "command"
command = '''todoist add "$OKF_TASK_TITLE ($OKF_TASK_REF)"'''
```

```toml title="Memos with curl (example, not run by the tests)"
# Memos API v1; set MEMOS_URL and MEMOS_TOKEN in the environment that starts okf tui. The JSON
# body is built by jq, so quotes and newlines in the task stay data.
[tui.tracker]
kind    = "command"
command = '''jq -n --arg t "$OKF_TASK_TITLE" --arg b "$OKF_TASK_BODY" --arg r "$OKF_TASK_REF" '{content: ("#maintenance " + $t + "\n\n" + $b + "\n\n" + $r)}' | curl -fsS -X POST "$MEMOS_URL/api/v1/memos" -H "Authorization: Bearer $MEMOS_TOKEN" -H 'Content-Type: application/json' -d @-'''
```

```toml title="Obsidian Tasks (kind file)"
[tui.tracker]
kind = "file"
file = "~/Obsidian/Tasks/okf-maintenance.md"
```

## herdr popup

herdr runs a command in a popup over the focused pane. Add an entry to `~/.config/herdr/config.toml`:

```toml title="~/.config/herdr/config.toml"
# okf tui for the catalogue above the focused pane's cwd
[[keys.command]]
key = "prefix+shift+o"
type = "popup"
description = "okf tui"
width = "100%"
height = "100%"
command = """
cd "${HERDR_ACTIVE_PANE_CWD:-$HOME}" || exit
okf tui || { echo "okf tui exited with $?"; read -r _; }
"""
```

The popup starts in the directory of the focused pane, so `okf tui` finds the catalogue or declared bundle above it, or the `root` of the user config. Pick any free key. Without a root `okf tui` prints its message and exits with code 3; the last line of the command keeps the popup open until you press enter, so you can read the message.
