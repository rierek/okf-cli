# Checker 0.3 on the catalogue after migrate: the errors that stay are content errors, not tool errors.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "okft check | awk '/^ERROR/{print $2}' | sort | uniq -c"
Enter
Sleep 10s
Type "okft check | tail -1"
Enter
Sleep 10s
Screenshot check
