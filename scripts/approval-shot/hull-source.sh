#!/bin/sh
# A source repository with a 0.2 bundle: copies bundle okf-OKF_cli of <catalogue> at <rev> (default: the pinned
# approval commit) to <dir>/okf and commits it. Use it as --root of `migrate --mount`.
# Usage: hull-source.sh <catalogue> <dir> [rev]
set -eu
catalogue=$1 dir=$2 rev=${3:-83f3a3cd}
rm -rf "$dir" && mkdir -p "$dir/okf"
git -C "$catalogue" archive "$rev" okf-OKF_cli | tar -x -C "$dir/okf" --strip-components=1
git -C "$dir" init -q
git -C "$dir" add -A
git -C "$dir" -c core.hooksPath=/dev/null -c user.name=approval -c user.email=approval@localhost commit -q -m 'source bundle in 0.2 form'
