# Look a term up: the compact list, by alias, by discouraged name, by ID, in a published register, a miss.
# seed: glossary
Sleep 800ms
Type "okft glossary list"
Sleep 600ms
Enter
Sleep 2s
Screenshot list
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "NO_COLOR=1 okft glossary list | head -n 5"
Sleep 600ms
Enter
Sleep 2s
Screenshot nocolor
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "okft glossary show Wurzel"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show 'base dir'"
Sleep 600ms
Enter
Sleep 2s
Screenshot show
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "okft glossary show 1b02"
Sleep 600ms
Enter
Sleep 2s
Screenshot id
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "okft glossary show Bundle"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show nonsense; echo exit $?"
Sleep 600ms
Enter
Sleep 2s
Screenshot published
