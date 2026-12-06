package glossarycmd

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/glossary"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func renderVerb() cli.Verb {
	return cli.Verb{
		Name: "render", Help: "print the glossary content of a collection",
		Description: "print what `insert` and `update` write between the markers of a block for COLLECTION: " +
			"its terms (nested collections and descendants of assigned terms resolved, each term once) " +
			"in the form of the collection, list or table, with names in `names_lang` where an alias in " +
			"that language exists. Own drafts are shown; a draft of another register never is. " +
			"--json prints the content in the envelope.",
		Args: []cli.Arg{
			{Dest: "collection", Metavar: []string{"COLLECTION"}, Help: "name, alias, handle or ID of the collection"},
			cli.JSON(),
		},
	}
}

func insertVerb() cli.Verb {
	return cli.Verb{
		Name: "insert", Help: "append a glossary block for a collection to a document",
		Description: "append the block `<!-- okf:glossary HANDLE -->` … `<!-- /okf:glossary -->` with the " +
			"rendered content of COLLECTION at the end of DOC, after a blank line. Every other byte of " +
			"the document stays; the running text gets no marker. A document may hold several blocks. " +
			"DOC is a Markdown document, a path relative to the root. --dry-run prints the diff and writes nothing.",
		Args: []cli.Arg{
			{Dest: "doc", Metavar: []string{"DOC"}, Help: "document, relative to the root"},
			{Dest: "collection", Metavar: []string{"COLLECTION"}, Help: "name, alias, handle or ID of the collection"},
			docsDryRunFlag("the documents"), cli.JSON(),
		},
	}
}

func updateVerb() cli.Verb {
	return cli.Verb{
		Name: "update", Help: "regenerate the glossary blocks of documents from the register",
		Description: "regenerate the content of every glossary block in the given documents, by default in all " +
			"Markdown documents of the root, from the current state of the register. Marker lines and all " +
			"text outside the markers stay byte for byte; hand edits inside a block are overwritten. A " +
			"marker in a fenced code block is no block. A block whose handle names no collection is " +
			"reported and left as it is, the other blocks are still updated, and the command exits " +
			"non-zero. A block that needs a register the host does not give is skipped with a note. " +
			"The register is healed in the same step: a pointer to an entry of another register whose " +
			"handle is stale (the origin renamed the entry) gets the current handle; nothing outside the " +
			"own root is written. --dry-run prints the diffs and writes nothing.",
		Args: []cli.Arg{
			{Dest: "docs", Nargs: cli.ZeroOrMore, Metavar: []string{"DOC"}, Help: "documents, relative to the root (default: all)"},
			docsDryRunFlag("the documents and the register"), cli.JSON(),
		},
	}
}

// docsDryRunFlag is `--dry-run` of the verbs that write documents: unchanged names what stays as it is.
func docsDryRunFlag(unchanged string) cli.Arg {
	flag := dryRunFlag()
	flag.Help = "print the diffs and leave " + unchanged + " unchanged"
	return flag
}

// openOwn opens the registers of the root for a verb that needs the own one, and forwards the notes
// of the core before the answer, as `show` does.
func openOwn(root string) (*glossary.Set, error) {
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
	return set, nil
}

// runRender is `glossary render`.
func runRender(root string, a *cli.Args) (any, error) {
	set, err := openOwn(root)
	if err != nil {
		return nil, err
	}
	col, err := set.Own.Collection(a.String("collection"))
	if err != nil {
		return nil, err
	}
	rendered := set.Render(col)
	if len(rendered.Missing) > 0 {
		envelope.Note(fmt.Sprintf("incomplete: the terms of %s are missing, the host does not give them", strings.Join(rendered.Missing, ", ")))
	}
	if a.JSON {
		return pyjson.O("handle", set.Own.HandleOf(col), "id", col.ID, "content", rendered.Text, "missing", orEmpty(rendered.Missing)), nil
	}
	stdio.Print(rendered.Text)
	return nil, nil
}

// runInsert is `glossary insert`.
func runInsert(root string, a *cli.Args) (any, error) {
	set, err := openOwn(root)
	if err != nil {
		return nil, err
	}
	edit, err := set.PlanInsert(root, a.String("doc"), a.String("collection"))
	if err != nil {
		return nil, err
	}
	return answerDocs(root, nil, []*glossary.DocEdit{edit}, a)
}

// runUpdate is `glossary update`.
func runUpdate(root string, a *cli.Args) (any, error) {
	set, err := openOwn(root)
	if err != nil {
		return nil, err
	}
	edits, err := set.PlanUpdate(root, a.Strings("docs"))
	if err != nil {
		return nil, err
	}
	plan, stale := set.PlanHeal()
	return answerDocs(root, &healing{plan, stale}, edits, a)
}

// healing is the register part of `update` (R13): the plan that replaces the stale handles of
// pointers to other registers, and the pointers it replaces.
type healing struct {
	plan  *glossary.Plan
	stale []glossary.StaleHandle
}

// registerPlan is the register plan to write; nil for insert, which changes documents only.
func (h *healing) registerPlan() *glossary.Plan {
	if h == nil {
		return nil
	}
	return h.plan
}

// changed reports whether the register file changes.
func (h *healing) changed() bool { return h != nil && len(h.plan.Changes) > 0 }

// answerDocs ends insert and update: the documents are written unless the run is dry, then the
// answer is printed. A document with an unusable block is written all the same, that block as it
// was; the run then ends with an error that carries the answer.
func answerDocs(root string, heal *healing, edits []*glossary.DocEdit, a *cli.Args) (any, error) {
	dry := a.Bool("dry_run")
	if !dry {
		if err := glossary.ApplyUpdate(root, heal.registerPlan(), edits); err != nil {
			return nil, err
		}
	}
	data := docsData(edits, heal, !dry && (heal.changed() || slices.ContainsFunc(edits, (*glossary.DocEdit).Changed)))
	failed := 0
	for _, e := range edits {
		for _, b := range e.Blocks {
			if b.Status == glossary.BlockError {
				failed++
			}
		}
	}
	if !a.JSON {
		stdio.Print(docsText(edits, heal, a))
	}
	if failed > 0 {
		return nil, okferr.WithResult(okferr.InvalidInput, textout.Plural(failed, "block or marker", "blocks or markers")+" left unchanged", data)
	}
	nextStep(a, heal.changed() || slices.ContainsFunc(edits, (*glossary.DocEdit).Changed))
	if a.JSON {
		return data, nil
	}
	return nil, nil
}

// docsText is a line per block, then for a dry run the diffs, then the summary.
func docsText(edits []*glossary.DocEdit, heal *healing, a *cli.Args) string {
	dry, paint := a.Bool("dry_run"), textout.Stdout()
	var sb strings.Builder
	healed := 0
	if heal != nil {
		for _, s := range heal.stale {
			word := "healed"
			if dry {
				word = paint("would") + " heal"
			}
			fmt.Fprintf(&sb, "%s %s  %s: %s to %s\n", word, s.Record.ID, s.Field, s.From, s.To)
			healed++
		}
	}
	counts := map[string]int{}
	for _, e := range edits {
		for _, b := range e.Blocks {
			counts[b.Status]++
			status := paint(b.Status)
			if dry && (b.Status == glossary.BlockUpdated || b.Status == glossary.BlockInserted) {
				status = paint("would") + " be " + b.Status
			}
			switch {
			case b.Status == glossary.BlockError && b.Handle == "":
				fmt.Fprintf(&sb, "%s:%d  %s: %s\n", e.Path, b.Line, status, b.Message)
			case b.Message != "":
				fmt.Fprintf(&sb, "%s:%d  %s  %s: %s\n", e.Path, b.Line, b.Handle, status, b.Message)
			default:
				fmt.Fprintf(&sb, "%s:%d  %s  %s\n", e.Path, b.Line, b.Handle, status)
			}
		}
	}
	if dry {
		if heal.changed() {
			sb.WriteString(heal.plan.Diff())
		}
		for _, e := range edits {
			sb.WriteString(e.Diff())
		}
	}
	errWord := "errors"
	if counts[glossary.BlockError] == 1 {
		errWord = "error"
	}
	sb.WriteString(summaryLine(a, tally{healed, "healed", true},
		tally{counts[glossary.BlockInserted], "inserted", true}, tally{counts[glossary.BlockUpdated], "updated", true},
		tally{counts[glossary.BlockUnchanged], "unchanged", false}, tally{counts[glossary.BlockSkipped], "skipped", false},
		tally{counts[glossary.BlockError], errWord, false}))
	return sb.String()
}

// docsData is the answer for the envelope: every document with its blocks.
func docsData(edits []*glossary.DocEdit, heal *healing, applied bool) pyjson.Obj {
	files := make([]pyjson.Obj, len(edits))
	for i, e := range edits {
		blocks := make([]pyjson.Obj, len(e.Blocks))
		for j, b := range e.Blocks {
			blocks[j] = pyjson.O("line", b.Line, "handle", b.Handle, "status", b.Status)
			if b.Message != "" {
				blocks[j].Set("message", b.Message)
			}
		}
		files[i] = pyjson.O("path", e.Path, "changed", e.Changed(), "blocks", blocks)
	}
	data := pyjson.O("applied", applied, "files", files)
	if heal != nil {
		healed := make([]pyjson.Obj, len(heal.stale))
		for i, s := range heal.stale {
			healed[i] = pyjson.O("id", s.Record.ID, "field", s.Field, "from", s.From, "to", s.To)
		}
		data.Set("healed", healed)
	}
	return data
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
