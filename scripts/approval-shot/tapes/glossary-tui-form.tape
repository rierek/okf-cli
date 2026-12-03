# Edit a term in the TUI form: change the summary, save with ctrl+s. The CLI shows the same plan.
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
Ctrl+K
Sleep 1500ms
Type "The directory a command works on."
Sleep 2s
Screenshot edited
Ctrl+S
Sleep 2s
Screenshot saved
