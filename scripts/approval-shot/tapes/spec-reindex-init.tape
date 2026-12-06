# New bundle: reindex --init writes the bundle root index with okf_version 0.3, title and the managed listing.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "mkdir demo"
Enter
Sleep 1500ms
Type "cat > demo/erste-notiz.md <<'EOF'"
Enter
Sleep 1500ms
Type "---"
Enter
Sleep 1500ms
Type "type: Note"
Enter
Sleep 1500ms
Type "title: Erste Notiz"
Enter
Sleep 1500ms
Type "description: Eine Notiz im neuen Bündel."
Enter
Sleep 1500ms
Type "---"
Enter
Sleep 1500ms
Type "EOF"
Enter
Sleep 2s
Type "okft reindex demo --init | tail -2"
Enter
Sleep 4s
Type "cat demo/index.md"
Enter
Sleep 3s
Type "okft check demo | tail -1"
Enter
Sleep 4s
Screenshot init
