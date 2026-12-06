# Checker 0.3 on the catalogue before migrate (0.2 form): the table of rules, errors first, and the total line.
# catalogue: ~/.cache/okft-spec03-pre
# env: HOME=~/
Sleep 1s
Type "okft check | head -10"
Enter
Sleep 10s
Type "okft check | tail -2"
Enter
Sleep 10s
Screenshot check
