#!/usr/bin/env bash
# Puts the glossary demo into a THROWAWAY catalogue (default ~/.cache/okft-catalogue): a register `demo`, two published
# registers (tem, softarch) and a bundle `glossary-demo` with one glossary block. Running it again resets the demo to its
# start state. Refuses the live catalogue. Reset the whole catalogue instead: git -C <catalogue> checkout . && git -C <catalogue> clean -fd
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
kc=${1:-$HOME/.cache/okft-catalogue}
live=$HOME/Obsidian/Knowledge-Catalogue
[[ -d $kc ]] || { echo "seed-glossary: $kc is no directory" >&2; exit 2; }
kc=$(cd "$kc" && pwd -P)
case "$kc/" in "$(cd "$live" && pwd -P)/"*) echo "seed-glossary: $kc is the live catalogue; use a throwaway copy" >&2; exit 2;; esac
demo=$here/glossary-demo
# restore the tracked .okf.toml when the catalogue is a git checkout, else cut an earlier demo block
if git -C "$kc" rev-parse --git-dir >/dev/null 2>&1; then git -C "$kc" checkout -- .okf.toml 2>/dev/null || true
else sed -i.bak '/^# Glossary demo of the approval media/,$d' "$kc/.okf.toml" && rm -f "$kc/.okf.toml.bak"; fi
rm -rf "$kc/.glossary" "$kc/glossary-demo"
mkdir -p "$kc/.glossary" "$kc/glossary-demo"
cp -R "$demo/registers/." "$kc/.glossary/"
cp "$demo"/bundle/*.md "$kc/glossary-demo/"
[[ -f $kc/.okf.toml ]] || : > "$kc/.okf.toml"
cat "$demo/okf-toml.append" >> "$kc/.okf.toml"
echo "glossary demo in $kc: scope demo, published tem and softarch, bundle glossary-demo"

# Project part: three project roots (demo, tem, softarch) whose registers declare each other, so `O` can jump from a
# foreign term into its source project. XDG_CONFIG_HOME of the project demo points at $proj/config, so the TUI
# settings of the PO (theme) do not apply there.
proj=${2:-$HOME/.cache/okft-projects}
for p in demo tem softarch config; do rm -rf "${proj:?}/$p"; done
mkdir -p "$proj"/{demo,tem,softarch}/.glossary "$proj/config/okf"
printf '[register]\nscope = "demo"\nfile = ".glossary/demo.jsonl"\ninclude = ["tem", "softarch"]\n' > "$proj/demo/.okf.toml"
cp "$demo/registers/demo.jsonl" "$demo/registers/demo.schema.toml" "$proj/demo/.glossary/"
mkdir -p "$proj/demo/glossary-demo" && cp "$demo"/bundle/*.md "$proj/demo/glossary-demo/"
printf '[register]\nscope = "tem"\nfile = ".glossary/tem.jsonl"\ninclude = ["demo"]\n' > "$proj/tem/.okf.toml"
cp "$demo/registers/published/tem.jsonl" "$proj/tem/.glossary/tem.jsonl"
printf '[register]\nscope = "softarch"\nfile = ".glossary/softarch.jsonl"\n' > "$proj/softarch/.okf.toml"
cp "$demo/registers/published/softarch.jsonl" "$proj/softarch/.glossary/softarch.jsonl"
printf '[registers]\ndemo = "%s"\ntem = "%s"\nsoftarch = "%s"\n' "$proj/demo/.glossary/demo.jsonl" "$proj/tem/.glossary/tem.jsonl" "$proj/softarch/.glossary/softarch.jsonl" > "$proj/config/okf/config.toml"
wt=$(cd "$here/../.." && pwd)
(cd "$wt/go" && go build -o bin/okft ./cmd/okf)
# the bundle copy carries a block of the register; render it so the project demo validates
XDG_CONFIG_HOME=$proj/config "$wt/go/bin/okft" --root "$proj/demo" glossary update >/dev/null
echo "Catalogue demo: okft tui"
echo "Project demo (jump with O; TUI defaults, XDG_CONFIG_HOME is redirected): XDG_CONFIG_HOME=$proj/config $wt/go/bin/okft --root $proj/demo tui"
