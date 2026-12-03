# The same concept file after migrate (committed): timestamp became generated and verified; the whole migration in one stat line.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "head -15 development-tooling/project-registry-referenz.md | cut -c1-100"
Enter
Sleep 3s
Type "git diff HEAD~1 --stat | tail -1"
Enter
Sleep 4s
Screenshot file
