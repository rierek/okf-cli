# Single-bundle mode: the root is one bundle (the spec example acme_retail).
# catalogue: ~/.cache/okft-spec03-acme
# env: HOME=~/
Sleep 1s
Type "okft check"
Enter
Sleep 4s
Type "okft build-index"
Enter
Sleep 4s
Type "okft find margin --limit 3 | grep -E '^(rank|path)'"
Enter
Sleep 4s
Screenshot single
