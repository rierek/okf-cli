#!/bin/sh
# The four screenshots of the two `compare` widgets of the spec 0.3 report (approval capture records only `after` entries,
# and a compare keeps them under before/after). Writes light and dark PNGs into <bundle>/media.
# Usage (from the checkout of head): scripts/approval-shot/spec-compare-shots.sh <bundle-dir>
set -eu
media=$1/media
mkdir -p "$media"
shot() { # <tape#shot> <out-name>
  just approval-shot tape "scripts/approval-shot/tapes/$1" after "$media/$2.png"
  just approval-shot tape "scripts/approval-shot/tapes/$1?theme=dark" after "$media/$2.dark.png"
}
shot spec-check-pre.tape#check check-pre
shot spec-check-post.tape#check check-post
shot spec-file-pre.tape#file file-pre
shot spec-file-post.tape#file file-post
