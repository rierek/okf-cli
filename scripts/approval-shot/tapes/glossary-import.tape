# Import an old Markdown glossary once: dry run, real run, a second run takes nothing.
# seed: glossary
Sleep 800ms
Type "okft glossary import glossary-demo/old-glossary.md --dry-run"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary import glossary-demo/old-glossary.md"
Sleep 600ms
Enter
Sleep 2s
Screenshot import
Type "okft glossary import glossary-demo/old-glossary.md"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary list | grep draft"
Sleep 600ms
Enter
Sleep 2s
Screenshot again
