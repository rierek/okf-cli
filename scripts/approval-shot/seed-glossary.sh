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
cp "$demo/bundle/language.md" "$kc/glossary-demo/language.md"
[[ -f $kc/.okf.toml ]] || : > "$kc/.okf.toml"
cat "$demo/okf-toml.append" >> "$kc/.okf.toml"
echo "glossary demo in $kc: scope demo, published tem and softarch, bundle glossary-demo"
