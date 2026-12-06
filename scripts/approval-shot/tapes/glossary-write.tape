# Write terms: plan with --dry-run, apply, a word clash is refused, set changes fields, a name changes only through rename.
# seed: glossary
Sleep 800ms
Type@40ms "okft glossary add --name Aspect --summary 'A named function area.' --alias Facette@de --parent demo.trm.bundle --dry-run | grep -v '^ '"
Sleep 600ms
Enter
Sleep 2s
Screenshot plan
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type@40ms "okft glossary add --name Aspect --summary 'A named function area.' --alias Facette@de --parent demo.trm.bundle"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary add --name Wurzel --summary x"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary set Aspect status=approved"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary set Aspect name=Facet"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary show Facette"
Sleep 600ms
Enter
Sleep 2s
Screenshot apply
