# Rename an entry in the TUI, see a remove refused, put a marker into the buffer, remove an unused term.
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
Type "R"
Sleep 2s
Screenshot rename
Ctrl+U
Sleep 1500ms
Type "Core words"
Sleep 1s
Enter
Sleep 2s
Screenshot plan
Enter
Sleep 2s
Screenshot done
Type "D"
Sleep 2s
Screenshot refuse
Escape
Sleep 1500ms
Type "m"
Sleep 2s
Screenshot marker
Down
Sleep 1500ms
Down
Sleep 1500ms
Down
Sleep 1500ms
Enter
Sleep 2s
Screenshot hierarchy
Down
Sleep 1500ms
Down
Sleep 1500ms
Down
Sleep 2s
Type "D"
Sleep 2s
Screenshot confirm
Enter
Sleep 2s
Screenshot removed
Type "b"
Sleep 2s
Type "b"
Sleep 2s
Screenshot buffer
