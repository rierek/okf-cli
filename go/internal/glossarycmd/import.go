package glossarycmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

func importVerb() cli.Verb {
	return cli.Verb{
		Name: "import", Help: "take over a Markdown glossary into the own register as draft terms",
		Description: "read FILE, a Markdown glossary in the shape of bullets, a table or a linked list, " +
			"and add one term per entry to the own register, all in status draft. An entry whose name " +
			"equals the name, an alias or an avoid entry of another term (case-blind, by slug) is skipped " +
			"with a note naming that term; a line the reader cannot read is skipped with its line " +
			"number. Run twice on the same file, the second run imports nothing. This verb is the only " +
			"way a Markdown glossary enters the register. --dry-run prints the same report and writes " +
			"nothing; --json lists imported and skipped entries with their line numbers.",
		Args: []cli.Arg{
			{Dest: "file", Metavar: []string{"FILE"}, Help: "the Markdown glossary to import"},
			dryRunFlag(), cli.JSON(),
		},
	}
}

// runImport is `glossary import`: the core plans, settle applies, this prints the report.
func runImport(root string, a *cli.Args) (any, error) {
	file := a.String("file")
	text, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, okferr.Newf(okferr.NotFound, "no such file: %s", file)
	} else if err != nil {
		return nil, okferr.Newf(okferr.InvalidInput, "%s: %v", file, err)
	}
	reg, err := glossary.Open(root)
	if err != nil {
		return nil, err
	}
	for _, note := range reg.Notes {
		envelope.Note(note)
	}
	imp := reg.PlanImport(string(text), glossary.NewDependentCheck(root))
	data, err := settle(root, imp.Plan, a)
	if err != nil {
		return nil, err
	}
	if a.JSON {
		data.Set("source", file)
		data.Set("shape", imp.Shape)
		data.Set("imported", importedData(imp.Imported))
		data.Set("skipped", skippedData(imp.Skipped))
		return data, nil
	}
	stdio.Print(importText(imp, a.Bool("dry_run")))
	return nil, nil
}

func importedData(list []glossary.Imported) []pyjson.Obj {
	out := make([]pyjson.Obj, len(list))
	for i, t := range list {
		out[i] = pyjson.O("line", t.Line, "name", t.Name, "id", t.ID, "handle", t.Handle)
		if t.Note != "" {
			out[i].Set("note", t.Note)
		}
	}
	return out
}

func skippedData(list []glossary.Skipped) []pyjson.Obj {
	out := make([]pyjson.Obj, len(list))
	for i, s := range list {
		out[i] = pyjson.O("line", s.Line)
		if s.Name != "" {
			out[i].Set("name", s.Name)
		}
		out[i].Set("reason", s.Reason)
		if s.Term != "" {
			out[i].Set("term", s.Term)
		}
	}
	return out
}

// importText is the report: one line per entry and per skipped line, in the order of the file.
// A dry run prints the same lines, worded as plan (`would import`), and says that it wrote nothing.
func importText(imp *glossary.Import, dry bool) string {
	type row struct {
		line int
		text string
	}
	var rows []row
	for _, t := range imp.Imported {
		verb := "imported"
		if dry {
			verb = "would import"
		}
		text := fmt.Sprintf("%s %s as draft", verb, t.Name)
		if t.Note != "" {
			text += " (" + t.Note + ")"
		}
		rows = append(rows, row{t.Line, text})
	}
	for _, s := range imp.Skipped {
		text := fmt.Sprintf("skipped line %d: ", s.Line)
		if s.Name != "" {
			text += s.Name + ": "
		}
		rows = append(rows, row{s.Line, text + s.Reason})
	}
	slices.SortStableFunc(rows, func(a, b row) int { return a.line - b.line })
	var sb strings.Builder
	for _, r := range rows {
		sb.WriteString(r.text + "\n")
	}
	if dry {
		sb.WriteString("dry run: the register file stays unchanged\n")
	}
	return sb.String()
}
