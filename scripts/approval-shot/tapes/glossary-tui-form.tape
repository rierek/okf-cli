# Edit a term in the TUI form: the summary opens the multi-line editor, the description the same box; ctrl+s saves.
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
Down
Sleep 2s
Screenshot term
Type "e"
Sleep 2s
Screenshot form
Enter
Sleep 2s
Screenshot editor
Type " It is also the base of every relative path."
Sleep 2s
Screenshot typed
Ctrl+S
Sleep 2s
Screenshot back
Tab
Sleep 1500ms
Enter
Sleep 2s
Screenshot description
Escape
Sleep 1500ms
Ctrl+S
Sleep 2s
Screenshot saved
