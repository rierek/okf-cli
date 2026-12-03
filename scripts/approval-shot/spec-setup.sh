#!/bin/sh
# Spec 0.3 approval fixtures (tapes spec-*.tape). Builds three throwaway copies of the live catalogue at the pinned commit:
#   ~/.cache/okft-spec03-pre        pristine 0.2-form catalogue (before migrate)
#   ~/.cache/okft-spec03-post       pre + `migrate --apply` (committed)
#   ~/.cache/okft-spec03-published  post + a [published] table naming okf-OKF_cli (committed)
#   ~/.cache/okft-spec03-acme       copy of the vendored spec example bundle acme_retail (single-bundle mode)
# The live catalogue is only cloned. Usage: scripts/approval-shot/spec-setup.sh   (needs go/bin/okf: just go-build)
set -eu
PIN=83f3a3cd
here=$(cd "$(dirname "$0")/../.." && pwd)
okf=$here/go/bin/okf
cache=$HOME/.cache
[ -x "$okf" ] || { echo "spec-setup: $okf is missing: run just go-build" >&2; exit 1; }

rm -rf "$cache/okft-spec03-pre" "$cache/okft-spec03-post" "$cache/okft-spec03-published" "$cache/okft-spec03-acme"
git clone -q "$HOME/Obsidian/Knowledge-Catalogue" "$cache/okft-spec03-pre"
git -C "$cache/okft-spec03-pre" checkout -q "$PIN"

cp -cR "$cache/okft-spec03-pre" "$cache/okft-spec03-post" 2>/dev/null || cp -R "$cache/okft-spec03-pre" "$cache/okft-spec03-post"
"$okf" --root "$cache/okft-spec03-post" migrate --apply --actor '*=human:erik' --verified '*=human:erik' >/dev/null
git -C "$cache/okft-spec03-post" add -A
git -C "$cache/okft-spec03-post" -c core.hooksPath=/dev/null -c user.name=approval -c user.email=approval@localhost commit -q -m 'migrate to 0.3'

cp -cR "$cache/okft-spec03-post" "$cache/okft-spec03-published" 2>/dev/null || cp -R "$cache/okft-spec03-post" "$cache/okft-spec03-published"
printf '\n[published]\n"okf-OKF_cli" = "%s/dev/main/OKF_cli/okf"\n' "$HOME" >> "$cache/okft-spec03-published/.okf.toml"
git -C "$cache/okft-spec03-published" -c core.hooksPath=/dev/null -c user.name=approval -c user.email=approval@localhost commit -q -am 'declare published copy'
cp -R "$here/go/internal/check/testdata/okf-examples/acme_retail" "$cache/okft-spec03-acme"
echo "spec-setup: ready ($cache/okft-spec03-{pre,post,published,acme})"
