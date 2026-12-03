# Writers refuse a published copy (exit 2) and run on a normal bundle (exit 0); the checker still reads the copy.
# catalogue: ~/.cache/okft-spec03-published
# env: HOME=~/
Sleep 1s
Type "okft reindex okf-OKF_cli; echo exit $?"
Enter
Sleep 3s
Type "okft reindex version-control-git; echo exit $?"
Enter
Sleep 4s
Type "okft check okf-OKF_cli | tail -1"
Enter
Sleep 6s
Screenshot published
