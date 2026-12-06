# Validate: docs before and after update, then a hand edit (a repeated ID, a wrong status), each check on its own.
# seed: glossary
Sleep 800ms
Type "okft glossary validate; echo exit $?"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary update"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary validate; echo exit $?"
Sleep 600ms
Enter
Sleep 2s
Screenshot docs
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type@30ms "sed -i '' '2s/1b02/0a01/; 4s/approved/bogus/' .glossary/demo.jsonl"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary validate data; echo exit $?"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary validate schema; echo exit $?"
Sleep 600ms
Enter
Sleep 2s
Screenshot data
