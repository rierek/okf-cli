#!/usr/bin/env bash
# Renders packaging/homebrew/okf-cli.rb.tmpl to stdout: render-formula.sh <version> <base-url> <dist-dir>
# <dist-dir> holds SHA256SUMS of the release artefacts (just dist).
set -euo pipefail
[ $# -ge 3 ] || { echo "usage: render-formula.sh <version> <base-url> <dist-dir>" >&2; exit 2; }
version=$1 base=$2 dist=$(cd "$3" 2>/dev/null && pwd || echo "$3")
cd "$(dirname "$0")/.."

sha() {
  local sum=""
  [ -f "$dist/SHA256SUMS" ] && sum=$(awk -v f="$1" '$2==f{print $1}' "$dist/SHA256SUMS")
  [ -n "$sum" ] || { echo "render-formula: no sha256 for $1 in $dist/SHA256SUMS" >&2; exit 1; }
  printf '%s' "$sum"
}
darwin_arm64=$(sha okf-darwin-arm64)
darwin_amd64=$(sha okf-darwin-amd64)
linux_arm64=$(sha okf-linux-arm64)
linux_amd64=$(sha okf-linux-amd64)
skill=$(sha okf-skill.tar.gz)

out=$(sed -e "s|@VERSION@|$version|g" -e "s|@BASE@|$base|g" \
  -e "s|@SHA_DARWIN_ARM64@|$darwin_arm64|" \
  -e "s|@SHA_DARWIN_AMD64@|$darwin_amd64|" \
  -e "s|@SHA_LINUX_ARM64@|$linux_arm64|" \
  -e "s|@SHA_LINUX_AMD64@|$linux_amd64|" \
  -e "s|@SHA_SKILL@|$skill|" \
  packaging/homebrew/okf-cli.rb.tmpl)
if grep -q '@[A-Z_]*@' <<<"$out"; then echo "render-formula: unfilled placeholder" >&2; exit 1; fi
printf '%s\n' "$out"
