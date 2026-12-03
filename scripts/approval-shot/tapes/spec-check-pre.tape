# Checker 0.3 on the catalogue as it is before migrate (0.2 form): errors per rule and the total.
# catalogue: ~/.cache/okft-spec03-pre
# env: HOME=~/
Sleep 1s
Type "okft check | awk '$2==\"error\"&&$3~/^[0-9]+$/{print $3, $1}'"
Enter
Sleep 10s
Type "okft check | tail -1"
Enter
Sleep 10s
Screenshot check
