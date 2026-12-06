# The agent side: the part Project language in okf prime and prime --json, prime with a topic refused, an error envelope.
# seed: glossary
Sleep 800ms
Type "okft prime | grep -A 4 '^## Project language'"
Sleep 600ms
Enter
Sleep 2s
Screenshot prime
Type "okft prime --json | jq -r '.data.language'"
Sleep 600ms
Enter
Sleep 2s
Type "okft prime foo 2>/dev/null; echo exit $?"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show nonsense --json | jq -c '{command, ok, code: .error.code}'"
Sleep 600ms
Enter
Sleep 2s
Screenshot json
