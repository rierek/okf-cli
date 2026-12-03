# Readers on the migrated catalogue: ctx, a search over all bundles, prime.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "okft ctx git-canon | head -4 | cut -c1-110"
Enter
Sleep 3s
Type "okft build-index"
Enter
Sleep 6s
Type "okft find 'branch model' --limit 2 | grep -E '^(rank|path)'"
Enter
Sleep 4s
Type "okft prime | sed -n 1p"
Enter
Sleep 3s
Screenshot read
