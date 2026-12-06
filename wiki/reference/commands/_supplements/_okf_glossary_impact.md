`okf glossary impact TARGET` answers "who uses this?" before you change or remove a term or collection. It reads, writes nothing, and lists every use of the entry on this host.

`TARGET` is the handle, `handle#id`, name or ID of a term, collection, term reference or collection reference. It must name exactly one entry over the registers of the host. An ID or name that several registers hold exits 2 and lists every hit as `handle#id` (with `--json` also as `hits` in the error data); no hit exits 3. A handle names its register, so `a.trm.alpha` never meets the `Alpha` of another register.

## Options

- `--json`: print the target, the uses (`register`, `field`, `entry`, `kind`, `route`, `via`) and the not-checked list in the envelope.

## Where it looks

- **Registers.** The own register, the registers the root includes, and every register the user config `[registers]` maps, each read as it stands. A register the host maps is read even when the root does not include it: the owner of a term sees its dependents. At a KC root the published registers count and the host mapping does not.
- **Documents.** The Markdown documents of this root. A block counts when the collection of its marker shows the entry.

## Uses

Each use has a register, a field, the entry that holds it and a kind:

| kind | meaning |
|------|---------|
| `parent` | a term whose `parents` holds the entry |
| `member` | a collection whose `members` holds the entry |
| `reference` | a term or collection reference whose `target` is the entry |
| `pointer` | an extension pointer field that holds the entry |
| `enum` | an enumeration field of a record that holds the entry as value |
| `enum_from` | an enumeration field of a schema extension that names the entry as its origin |
| `inherited` | a collection that shows the term without holding it as member (a collection reference holds `target`) |
| `block` | a document block (`path:line`) that shows the entry |

For `enum_from` the entry is the extension file. A pointer that runs through a reference of that register is a use of the term too; the route says which: `through term reference b#1002`. `via` holds that reference as `scope#id` (empty when the use runs through none; a nested collection takes the reference of the route inside it). A use that a reference only makes visible (an enumeration value) may carry another reference or none, so do not filter the uses of one reference by `via`: ask for that reference itself, which lists exactly the uses that run through it.

When TARGET is a term reference, the uses of its origin that exist only because of it are listed too, each with `via` naming the reference: the collections that show the term, the document blocks, and the enumeration values that are valid only because this reference makes the term visible. They are the uses that would be gone if the reference were removed. A term reference is asked about from its own root: from another root it is no entry (`no entry`). The enumeration value counts on any entry of the origin's register that the reference makes visible, also a child that reach `subtree` brings.

## Route

An `inherited` use names how the collection comes to show the term:

- `descendant of <term>`: the term sits below a member (assigning a parent brings all its descendants).
- `through term reference <id> to <term> (reach subtree)`: a term reference brings it.
- `through collection <handle>`: a nested collection holds it.
- `member of the origin collection <handle>`: a collection reference shows the members of its origin collection.
- `own child of <term>, reached by the origin collection <handle>`: an own term below a term the origin collection reaches; the same collection differs per root.

Membership is computed as each register sees it: a term that is a foreign draft is no member where it is invisible.

## Reach is no use

A register that reaches a term only through a `subtree` reference does not use it: the reference names another term, and nothing of that register shows or holds this one. It counts once the register uses the term: an own child, a collection that shows it, a document block, an enumeration value.

## Not checked

The last line, `not checked: …`, names what the command did not look at:

- a register the root includes that the host does not map or whose file is missing, and a register that a held register points at, or an enumeration field draws from, that the host does not give;
- a register whose extension file cannot be read (the register is read with the core schema) or is faulty: its extension fields were not checked;
- a block that needs such a register;
- always: registers this host does not map in `okf.config.toml` (at a KC root: registers that are not published) are not known, and the documents of other roots are not scanned.

Removing a mapping from `okf.config.toml` moves a register into that line only where the root includes it or a held register points at it. A register that nothing names and the host does not map is outside what the command can know; the fixed item says so.

## Example

```text
$ okf glossary impact c.trm.gamma
Kind       Register  Entry              Field    Route
reference  a         a#0002             target
member     a         a.col.mine#0003    members  through term reference a#0002
reference  b         b#3333             target
parent     b         b.trm.bchild#b0c1  parents  through term reference b#3333
block      a         docs/x.md:1        block    shown by collection a.col.mine#0003
not checked: registers this host does not map in okf.config.toml: not known, not checked; documents of other roots: only the documents of this root are scanned
impact: 5 uses of c.trm.gamma#c001
```
