# Migrate --apply, then a second run (plans 0 files) and the checker on the result.
# catalogue: ~/.cache/okft-spec03-pre
# env: HOME=~/
Sleep 1s
Type "okft migrate --apply --actor '*=human:erik' --verified '*=human:erik' | tail -1"
Enter
Sleep 40s
Type "okft migrate --actor '*=human:erik' --verified '*=human:erik' | tail -1"
Enter
Sleep 20s
Type "okft check | tail -1"
Enter
Sleep 10s
Screenshot apply
