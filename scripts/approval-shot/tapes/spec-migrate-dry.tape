# Migrate dry run on the 0.2 catalogue: steps and the summary line, nothing is written.
# catalogue: ~/.cache/okft-spec03-pre
# env: HOME=~/
Sleep 1s
Type "okft migrate --actor '*=human:erik' --verified '*=human:erik' | grep -E '^(step|migrate)'"
Enter
Sleep 20s
Type "git status --short | wc -l"
Enter
Sleep 3s
Screenshot dry
