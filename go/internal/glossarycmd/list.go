package glossarycmd

import (
	"slices"
	"strings"
	"unicode/utf8"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

func listVerb() cli.Verb {
	return cli.Verb{
		Name: "list", Help: "list the terms of the own register as a compact index",
		Description: "print a table with one row per term: handle, name and status under a header, in the order of the register " +
			"file (by ID); on a terminal the status is coloured unless NO_COLOR is set. The own terms come first, drafts included, then the terms of the included " +
			"registers that the own register references; a foreign draft and an unreferenced foreign " +
			"term are left out. Collections, references and removed entries are no terms. --json prints " +
			"each term with ID, aliases, discouraged names (`avoid`), summary, status, scope and origin, " +
			"and no description or reference. The register is the file named by [register] in the " +
			".okf.toml of the root.",
		Args: []cli.Arg{cli.JSON()},
	}
}

// runList is `glossary list`: the core gives the index, this prints it. Notes of the core go out
// before the answer, as in `show`. A root that declares no register is an error, not an empty list.
func runList(root string, a *cli.Args) (any, error) {
	set, err := glossary.OpenAll(root)
	if err != nil {
		return nil, err
	}
	if !set.Own.Declared {
		return nil, okferr.Newf(okferr.NotFound, "%s", glossary.NoRegisterNote)
	}
	for _, note := range slices.Concat(set.Own.Notes, set.Notes) {
		envelope.Note(note)
	}
	index := set.Index()
	if a.JSON {
		return listData(index), nil
	}
	stdio.Print(listText(index, stdoutPainter()))
	return nil, nil
}

// listText is the text answer: an aligned table, handle, name and status, under a header.
func listText(index []glossary.IndexEntry, paint painter) string {
	handleW, nameW := utf8.RuneCountInString("Term Reference"), utf8.RuneCountInString("Term")
	for _, e := range index {
		handleW = max(handleW, utf8.RuneCountInString(e.Handle))
		nameW = max(nameW, utf8.RuneCountInString(e.Record.Name))
	}
	var text strings.Builder
	text.WriteString(pad("Term Reference", handleW) + "  " + pad("Term", nameW) + "  Status\n")
	for _, e := range index {
		text.WriteString(pad(e.Handle, handleW) + "  " + pad(e.Record.Name, nameW) + "  " + paint(e.Record.Status) + "\n")
	}
	return text.String()
}

// listData is the index for the envelope: the compact fields of each term, none of the long ones.
func listData(index []glossary.IndexEntry) pyjson.Obj {
	terms := make([]pyjson.Obj, 0, len(index))
	for _, e := range index {
		rec := e.Record
		avoid := rec.Avoid
		if avoid == nil {
			avoid = []string{}
		}
		terms = append(terms, pyjson.O("handle", e.Handle, "id", rec.ID, "name", rec.Name,
			"aliases", rec.AliasObjs(), "avoid", avoid, "summary", rec.Summary, "status", rec.Status,
			"scope", e.Scope, "origin", e.Origin))
	}
	return pyjson.O("terms", terms)
}
