# Migrate a source repository with --mount: same result as the catalogue run, byte for byte.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "$OKFT_DIR/scripts/approval-shot/hull-source.sh $KC /tmp/okft-hull"
Enter
Sleep 3s
Type "okft --root /tmp/okft-hull/okf migrate --mount $KC/okf-OKF_cli --actor '*=human:erik' --verified '*=human:erik' | tail -1"
Enter
Sleep 8s
Type "okft --root /tmp/okft-hull/okf migrate --mount $KC/okf-OKF_cli --apply --actor '*=human:erik' --verified '*=human:erik' | tail -1"
Enter
Sleep 8s
Type "okft --root /tmp/okft-hull/okf check --mount $KC/okf-OKF_cli | tail -1"
Enter
Sleep 8s
Type "diff -rq /tmp/okft-hull/okf $KC/okf-OKF_cli && echo gleich"
Enter
Sleep 3s
Screenshot mount
