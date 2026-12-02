package glossarycmd

import (
	"os"
	"slices"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

func exportVerb() cli.Verb {
	return cli.Verb{
		Name: "export", Help: "export the whole own register as Markdown",
		Description: "print the whole own register as Markdown: the counts of terms, collections and " +
			"references, then every term, collection and reference once. --out writes the Markdown " +
			"to a file. --json prints the entries of the register in the envelope. The register is " +
			"the file named by [register] in the .okf.toml of the root.",
		Args: []cli.Arg{
			{Flags: []string{"--out"}, Metavar: []string{"FILE"}, Help: "write the Markdown to FILE"},
			cli.JSON(),
		},
	}
}

// runExport is `glossary export`: the core renders, this prints or writes. Notes of the core go out
// before the answer, as in `show`. A root that declares no register is an error, not an empty page.
func runExport(root string, a *cli.Args) (any, error) {
	set, err := glossary.OpenAll(root)
	if err != nil {
		return nil, err
	}
	reg := set.Own
	if !reg.Declared {
		return nil, okferr.Newf(okferr.NotFound, "%s", glossary.NoRegisterNote)
	}
	for _, note := range slices.Concat(reg.Notes, set.Notes) {
		envelope.Note(note)
	}
	markdown := set.Markdown()
	if out := a.String("out"); out != "" {
		if err := os.WriteFile(out, []byte(markdown), 0o666); err != nil {
			return nil, err
		}
		if !a.JSON {
			stdio.Println("wrote " + out)
			return nil, nil
		}
	} else if !a.JSON {
		stdio.Print(markdown)
		return nil, nil
	}
	return exportData(set), nil
}

// exportData is the own register for the envelope: the scope, the counts and every entry (tombstones
// excluded) as `show` gives a hit, in the order of the Markdown.
func exportData(set *glossary.Set) pyjson.Obj {
	reg := set.Own
	counts := pyjson.O("terms", reg.Count(glossary.KindTerm), "collections", reg.Count(glossary.KindCollection),
		"term_references", reg.Count(glossary.KindTermRef), "collection_references", reg.Count(glossary.KindColRef))
	entries := []pyjson.Obj{}
	for _, kind := range []glossary.Kind{glossary.KindTerm, glossary.KindCollection, glossary.KindTermRef, glossary.KindColRef} {
		for _, rec := range reg.OfKind(kind) {
			entry := pyjson.O("handle", reg.HandleOf(rec), "id", rec.ID, "kind", string(rec.Kind), "entry", rec.Obj())
			if rec.Kind == glossary.KindTerm {
				entry.Set("parents", set.Pointers(reg, rec.Parents))
			}
			entries = append(entries, entry)
		}
	}
	return pyjson.O("scope", reg.Scope, "counts", counts, "entries", entries)
}
