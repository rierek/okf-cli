# Collections: create, assign with inheritance, render, put a block into a document, update, export.
# seed: glossary
Sleep 800ms
Type@40ms "okft glossary add --collection --name Facets --summary 'Facet words' --member Concept"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary assign Facets demo.trm.catalogue --dry-run"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary assign Facets demo.trm.catalogue"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary render Facets"
Sleep 600ms
Enter
Sleep 2s
Screenshot assign
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "okft glossary insert glossary-demo/language.md Facets"
Sleep 600ms
Enter
Sleep 2s
Type "okft glossary update"
Sleep 600ms
Enter
Sleep 2s
Type "tail -n 12 glossary-demo/language.md"
Sleep 600ms
Enter
Sleep 2s
Screenshot blocks
Type "clear"
Sleep 600ms
Enter
Sleep 1500ms
Type "okft glossary export | head -n 28"
Sleep 600ms
Enter
Sleep 2s
Screenshot export
