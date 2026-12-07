#!/usr/bin/env bash
# Local check of packaging/homebrew/okf-cli.rb.tmpl (OKFT-qg0o, D11): install the host binary built by
# `just dist` and the skill tarball from file:// in a throwaway local tap, run `brew test`, and prove
# the installed binary without Python or uv. brew builds nothing.
# Nothing goes to a public tap, no tag is made or read, the real HOME is not written by okf itself.
# The release url, sha256 and version of the rendered formula are local (scripts/render-formula.sh).
# The check names the formula okf-cli-check and makes it keg-only: an installed okf-cli of the same
# machine stays untouched (same Cellar name would replace it, same bin/okf link would clash).
# Needs brew, go and just (for `just dist`). It still requires a commit first: the skill comes from HEAD.
# `HOMEBREW_NO_INSTALL_UPGRADE` keeps brew from upgrading anything: this check changes no installed
# formula besides its own throwaway keg. Run: just brew-local-check
set -euo pipefail
cd "$(dirname "$0")/.."
export HOMEBREW_NO_INSTALL_UPGRADE=1 HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_INSTALL_CLEANUP=1 HOMEBREW_NO_ANALYTICS=1 HOMEBREW_NO_ENV_HINTS=1
TAP=okf-check/local NAME=okf-cli-check FORMULA=packaging/homebrew/okf-cli.rb.tmpl
T="$(mktemp -d)"
fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok   $*"; }
cleanup() {
    brew uninstall --force "$NAME" >/dev/null 2>&1 || true
    brew untap "$TAP" >/dev/null 2>&1 || true
    rm -rf "$T"
}
trap cleanup EXIT
taps_before="$(brew tap)"; tags_before="$(git tag -l)"

# AC-01: the formula template
if grep -Eiq 'Language::Python|python|virtualenv' "$FORMULA"; then fail "$FORMULA names Python"; fi
if grep -Eiq '\buv\b' "$FORMULA"; then fail "$FORMULA names uv"; fi
if grep -Eq 'depends_on "(go|just)"' "$FORMULA"; then fail "$FORMULA needs a toolchain"; fi
ok "formula: no toolchain, python or uv"

just dist
(cd dist && shasum -a 256 -c SHA256SUMS >/dev/null) || fail "SHA256SUMS does not match dist/"
brew tap-new --no-git "$TAP" >/dev/null
dest="$(brew --repository "$TAP")/Formula/$NAME.rb"
scripts/render-formula.sh 0.0.0-local "file://$PWD/dist" dist \
    | awk '/^class OkfCli < Formula/ { print "class OkfCliCheck < Formula"; next }
           /^  conflicts_with / { next }
           /^  license / { print; print "  keg_only \"throwaway check, never linked\""; next }
           { print }' > "$dest"

# AC-02, AC-03
PATH="$(brew --prefix)/bin:/usr/bin:/bin" brew install "$TAP/$NAME"
keg="$(brew --prefix "$NAME")"
test -x "$keg/bin/okf" || fail "no $keg/bin/okf"
test -x "$keg/bin/okf-cli" || fail "no $keg/bin/okf-cli"
ok "installed prebuilt: $keg/bin/okf"
test "$("$keg/bin/okf" --version)" = "$(go/bin/okf --version)" || fail "keg binary differs from the host build"
brew test "$NAME"
ok "brew test"

# AC-04: throwaway HOME, PATH with the keg bin only (no uv, no claude CLI): the applied MCP registration
# starts the keg's binary with `mcp`, and the skill sits in the keg
mkdir "$T/home"
env -i HOME="$T/home" PATH="$keg/bin" "$keg/bin/okf" install --apply --only claude >/dev/null
grep -Fq "\"command\": \"$keg/bin/okf\"" "$T/home/.claude.json" && grep -q '^ *"mcp"$' "$T/home/.claude.json" \
    || fail "MCP registration is not '$keg/bin/okf mcp': $(cat "$T/home/.claude.json")"
test -f "$keg/skills/okf/SKILL.md" || fail "no skills/okf/SKILL.md in the keg"
ok "the MCP registration runs $keg/bin/okf mcp"

# AC-05: find with a PATH that holds only the keg bin
hits="$(env -i PATH="$keg/bin" "$keg/bin/okf" --root tests/catalogue find recipe)"
grep -q "^rank: *1$" <<<"$hits" || fail "okf find printed no hits: $hits"
ok "okf find recipe: $(grep -c "^rank: " <<<"$hits") hits, exit 0"

# AC-06
cleanup
trap - EXIT
test "$taps_before" = "$(brew tap)" || fail "tap list changed"
test "$tags_before" = "$(git tag -l)" || fail "tags changed"
ok "taps and tags unchanged; throwaway tap and keg removed"
