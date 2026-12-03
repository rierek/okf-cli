# Across projects: a published term, a reference with subtree reach, a collection reference, an enumeration field, a foreign rename.
# seed: glossary
Sleep 800ms
Type "okft glossary show Interface"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary reference softarch.trm.capability --reach subtree"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show Port"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary render 'Practice words'"
Sleep 600ms
Enter
Sleep 2s
Screenshot reference
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "okft glossary set Adapter part=softarch.trm.interface#5e5e"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary set Adapter part=softarch.trm.port#d5e6"
Sleep 600ms
Enter
Sleep 2s
Screenshot enum
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type@30ms "sed -i '' 's/veroeffentlicht/released/; s/Ver.*licht/Released/' .glossary/published/tem.jsonl"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show 9a09"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show Veröffentlicht; echo exit $?"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary validate | grep 'now called'"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary update"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary validate | grep -c 'now called'"
Sleep 600ms
Enter
Sleep 2s
Screenshot survival
