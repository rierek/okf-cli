# Rename across bundles: inbound links before, dry run, apply, inbound links after, ctx entry.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "okft refs version-control-git/branches.md --in | head -4"
Enter
Sleep 3s
Type "okft rename version-control-git/branches.md version-control-git/branch-model.md | tail -1"
Enter
Sleep 8s
Type "okft rename version-control-git/branches.md version-control-git/branch-model.md --apply | tail -3"
Enter
Sleep 8s
Type "okft refs version-control-git/branch-model.md --in | head -3"
Enter
Sleep 3s
Type "okft ctx show git-canon | grep -o 'version-control-git/[a-z-]*.md' | head -1"
Enter
Sleep 3s
Type "git status --short | wc -l"
Enter
Sleep 3s
Screenshot rename
