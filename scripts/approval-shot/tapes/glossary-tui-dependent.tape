# Approve a draft term in the TUI form: the second ctrl+s writes after the preview of what it changes in the project tem.
# seed: glossary
Sleep 800ms
Type "okft tui"
Sleep 600ms
Enter
Sleep 2s
Ctrl+K
Sleep 1500ms
Type "glossary"
Sleep 1s
Enter
Sleep 2s
Down
Sleep 1500ms
Enter
Sleep 2s
Down
Sleep 1500ms
Right
Sleep 2s
Down
Sleep 1500ms
Down
Sleep 2s
Screenshot draft
Type "e"
Sleep 2s
Tab
Sleep 1500ms
Tab
Sleep 1500ms
Ctrl+K
Sleep 1500ms
Type "approved"
Sleep 2s
Screenshot status
Ctrl+S
Sleep 2s
Screenshot preview
Ctrl+S
Sleep 2s
Screenshot written
