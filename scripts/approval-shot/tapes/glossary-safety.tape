# Safe writes: impact, a remove is refused while the entry is used, rename and approval warn about dependents, a tombstone stays.
# seed: glossary
Sleep 800ms
Type "okft glossary impact Catalogue"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary remove Catalogue; echo exit $?"
Sleep 600ms
Enter
Sleep 2s
Screenshot impact
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "okft glossary rename Catalogue Verzeichnis --dry-run | grep -v '^ '"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary set Register status=approved"
Sleep 600ms
Enter
Sleep 2s
Screenshot dependents
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "okft glossary remove Sketch"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show b2c3"
Sleep 600ms
Enter
Sleep 2s
Type "tail -n 2 .glossary/demo.jsonl"
Sleep 600ms
Enter
Sleep 2s
Screenshot tombstone
