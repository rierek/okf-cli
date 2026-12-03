# One rule with spec section and validate.py code, then how many rules okf and kc own.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "okft rule okf/link/resolves"
Enter
Sleep 2s
Type "okft rule | cut -d/ -f1 | sort | uniq -c"
Enter
Sleep 3s
Type "okft --version"
Enter
Sleep 2s
Screenshot rules
