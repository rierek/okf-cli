# The agent side: the part Project language of okf prime, and the JSON envelope of a glossary verb.
# seed: glossary
Sleep 800ms
Type "okft prime | grep -A 4 '^## Project language'"
Sleep 600ms
Enter
Sleep 2s
Screenshot prime
Type "okft glossary validate --json | cut -c1-220"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show Root --json | cut -c1-220"
Sleep 600ms
Enter
Sleep 2s
Screenshot json
