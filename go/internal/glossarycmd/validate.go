package glossarycmd

import (
	"fmt"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

func validateVerb() cli.Verb {
	return cli.Verb{
		Name: "validate", Help: "validate the schema, the data and the documents of the own register",
		Description: "run the checks of the own register: `schema` (the extension file beside the register and " +
			"the obsolete keys of the .okf.toml), `data` (the records) and `docs` (the blocks in documents). " +
			"Without CHECK all three run. Each error and warning is two lines: the first names the problem " +
			"in plain words with the document, line or entry it concerns, the second, indented, says what " +
			"to do. The output ends with a count line. Any error exits 4, warnings alone exit 0.",
		Args: []cli.Arg{
			{Dest: "check", Nargs: cli.Optional, Choices: glossary.CheckNames, Metavar: []string{"CHECK"}, Help: "the one check to run: " + strings.Join(glossary.CheckNames, ", ")},
			cli.JSON(),
		},
	}
}

// runValidate is `glossary validate`: the core checks, this prints. Findings are the answer, so
// they go to stdout (data in --json) and fail the call with non_conformant when one is an error.
func runValidate(root string, a *cli.Args) (any, error) {
	var names []string
	if check := a.String("check"); check != "" {
		names = []string{check}
	}
	report, err := glossary.Validate(root, names...)
	if err != nil {
		return nil, err
	}
	for _, note := range report.Notes {
		envelope.Note(note)
	}
	nerr, nwarn := report.Count(glossary.SeverityError), report.Count(glossary.SeverityWarning)
	var result any
	if a.JSON {
		rows := make([]pyjson.Obj, len(report.Findings))
		for i, f := range report.Findings {
			rows[i] = pyjson.O("check", f.Check, "severity", string(f.Severity), "subject", f.Subject, "message", f.Message, "fix", f.Fix)
		}
		result = pyjson.O("findings", rows, "count", pyjson.O("errors", nerr, "warnings", nwarn))
	} else {
		var sb strings.Builder
		for _, f := range report.Findings {
			fmt.Fprintf(&sb, "%s: %s\n  fix: %s\n", f.Severity, f.Message, f.Fix)
		}
		fmt.Fprintf(&sb, "%s: %s, %s\n", strings.Join(append([]string{"validate"}, names...), " "), plural(nerr, "error"), plural(nwarn, "warning"))
		stdio.Print(sb.String())
	}
	if nerr > 0 {
		return nil, okferr.WithResult(okferr.NonConformant, "", result)
	}
	return result, nil
}

// plural is "1 error", "2 errors".
func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
