// Package glossarycmd is the `glossary` command: the CLI adapter on the register core (package
// glossary). It parses the command line, forwards the notes of the core to the call-note path and
// prints text or the envelope data; the register logic lives in the core.
package glossarycmd

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/glossary"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

var handlers = map[string]cli.Handler{"show": runShow, "export": runExport, "list": runList, "validate": runValidate, "add": runAdd, "set": runSet,
	"assign": runAssign, "unassign": runUnassign, "import": runImport, "render": runRender, "insert": runInsert, "update": runUpdate,
	"rename": runRename, "reference": runReference, "impact": runImpact, "remove": runRemove}

// Register attaches `glossary` with its verbs.
func Register(app *cli.App) {
	app.Attach("glossary", cli.Spec{
		Verbs:       verbs(),
		VerbMetavar: "VERB",
		VerbHelp:    "glossary verb",
		Handler:     func(root string, a *cli.Args) (any, error) { return handlers[a.Path[1]](root, a) },
	})
}

func verbs() []cli.Verb {
	return []cli.Verb{{
		Name: "show", Help: "show a term of the own and the included registers by name, alias, handle or ID",
		Description: "find the entry that NAME names: its name, an alias, its handle (`handle#id` too) or " +
			"its ID. A discouraged name finds the right term and warns. Several hits are all listed; a " +
			"removed ID is reported as removed; no hit exits 3. The own register is the file named by " +
			"[register] in the .okf.toml of the root. Terms of the registers it references are found too; " +
			"--available adds the terms of every included register. A handle names its register: " +
			"`handle#id` reads that register only. A register the host does not map is skipped with a note.",
		Args: []cli.Arg{
			{Dest: "name", Metavar: []string{"NAME"}, Help: "name, alias, handle or ID of the entry"},
			{Flags: []string{"--available"}, Action: cli.StoreTrue, Help: "also find terms of included registers the own register does not reference"},
			{Flags: []string{"--origin"}, Choices: []string{"all", "own", "referenced"}, Default: "all", Metavar: []string{"ORIGIN"},
				Help: "show all hits (default), only the own ones or only the referenced ones; the hits keep their origin"},
			cli.JSON(),
		},
	}, exportVerb(), listVerb(), validateVerb(), addVerb(), setVerb(), assignVerb(), unassignVerb(), importVerb(), renderVerb(), insertVerb(), updateVerb(),
		renameVerb(), referenceVerb(), impactVerb(), removeVerb()}
}

// runShow is `glossary show`: the core finds, this prints. Notes of the core go out through the
// call-note path before the answer, a stderr line in text mode and a `warnings` entry in --json.
func runShow(root string, a *cli.Args) (any, error) {
	set, err := glossary.OpenAll(root)
	if err != nil {
		return nil, err
	}
	res := set.Lookup(a.String("name"), a.Bool("available"))
	found := len(res.Hits) + len(res.Removed)
	origin := a.String("origin")
	if origin != "all" {
		res = onlyOrigin(set, res, origin)
	}
	for _, note := range slices.Concat(set.Own.Notes, set.Notes, res.Notes) {
		envelope.Note(note)
	}
	data := showData(set, res)
	if len(res.Hits) == 0 && len(res.Removed) == 0 {
		where := "the own register"
		switch {
		case set.Published:
			where = "the published registers"
		case a.Bool("available"):
			where = "the available registers"
		case len(set.Others) > 0:
			where = "the own and the referenced registers"
		}
		message := fmt.Sprintf("no hit for %q in %s", a.String("name"), where)
		if found > 0 {
			message = fmt.Sprintf("no hit for %q with --origin %s: %s of other origins filtered out (--origin all lists them)", a.String("name"), origin, textout.Plural(found, "hit", "hits"))
		}
		return nil, okferr.WithResult(okferr.NotFound, message, data)
	}
	if a.JSON {
		return data, nil
	}
	stdio.Print(showText(set, res, textout.Stdout()))
	return nil, nil
}

// onlyOrigin narrows the view to the hits of one origin (R3): the filter changes what is listed,
// never a hit. A tombstone has no origin of its own except in the own register, so only an own
// one stays under --origin own; a tombstone of another register is in no filtered view.
func onlyOrigin(set *glossary.Set, res glossary.Result, origin string) glossary.Result {
	res.Hits = slices.DeleteFunc(slices.Clone(res.Hits), func(h glossary.Hit) bool { return h.Origin != origin })
	res.Removed = slices.DeleteFunc(slices.Clone(res.Removed), func(rec *glossary.Record) bool {
		return origin != glossary.OriginOwn || rec.Scope != set.Own.Scope
	})
	return res
}

func showData(set *glossary.Set, res glossary.Result) pyjson.Obj {
	hits := make([]pyjson.Obj, 0, len(res.Hits))
	for _, h := range res.Hits {
		hit := pyjson.O("handle", h.Handle, "id", h.Record.ID, "kind", string(h.Record.Kind),
			"scope", h.Scope, "origin", h.Origin, "match", string(h.Match), "entry", h.Record.Obj())
		if h.Record.Kind == glossary.KindTerm {
			hit.Set("parents", set.Pointers(h.Register, h.Record.Parents))
			hit.Set("collections", collectionHandles(set, h))
		}
		if h.Via != nil {
			hit.Set("via", viaData(h))
		}
		hits = append(hits, hit)
	}
	removed := make([]pyjson.Obj, 0, len(res.Removed))
	for _, rec := range res.Removed {
		removed = append(removed, pyjson.O("scope", rec.Scope, "id", rec.ID))
	}
	return pyjson.O("hits", hits, "removed", removed)
}

// collectionHandles are the handles of the own collections that hold the term of a hit: the
// computed view of R1, nothing of it is stored at the term.
func collectionHandles(set *glossary.Set, h glossary.Hit) []string {
	handles := []string{}
	for _, c := range set.CollectionsOf(h) {
		handles = append(handles, set.Own.HandleOf(c))
	}
	return handles
}

// showText is the text answer: one block per hit, or the removed IDs.
func showText(set *glossary.Set, res glossary.Result, paint textout.Painter) string {
	var sb strings.Builder
	for _, rec := range res.Removed {
		fmt.Fprintf(&sb, "%s:%s  removed (tombstone): the entry left register %s; its ID is never given out again\n", rec.Scope, rec.ID, rec.Scope)
	}
	blocks := make([]string, len(res.Hits))
	for i, h := range res.Hits {
		blocks[i] = hitText(set, h, collectionHandles(set, h), paint)
	}
	if len(blocks) > 1 {
		fmt.Fprintf(&sb, "%d hits:\n\n", len(blocks))
	}
	sb.WriteString(strings.Join(blocks, "\n\n"))
	if len(blocks) > 0 {
		sb.WriteString("\n")
	}
	return sb.String()
}

// originMark is the origin as the text answer marks it; a referenced entry names the register it
// comes from (R3, D60).
func originMark(h glossary.Hit) string {
	if h.Origin == glossary.OriginReferenced {
		return h.Origin + " from " + h.Scope
	}
	return h.Origin
}

// field is one line of the Fields section of a hit; status is painted, the others are plain.
type field struct{ key, value string }

// hitText is one hit: the head line, the summary, the description and the fields as aligned keys.
func hitText(set *glossary.Set, h glossary.Hit, collections []string, paint textout.Painter) string {
	reg, rec := h.Register, h.Record
	if rec.Kind == glossary.KindTermRef {
		return fmt.Sprintf("%s  %s  [%s]\n  reference to %s (reach %s)", rec.ID, rec.Kind, h.Origin, rec.Target, rec.Reach)
	}
	lines := []string{fmt.Sprintf("%s#%s  %s  [%s]", h.Handle, rec.ID, rec.Kind, originMark(h))}
	if h.Via != nil { // the direct reference, else the branch that brings the entry (R44)
		lines = append(lines, "  "+viaText(h))
	}
	summary := rec.Name
	if rec.Summary != "" {
		summary += " — " + rec.Summary
	}
	lines = append(lines, "  ## summary ##", "  "+summary)
	if rec.Description != "" {
		lines = append(lines, "", "  ## description ##", "  "+strings.ReplaceAll(rec.Description, "\n", "\n  "))
	}
	var fields []field
	switch rec.Kind {
	case glossary.KindColRef:
		fields = append(fields, field{"target", rec.Target})
	case glossary.KindCollection:
		form := rec.Form
		if rec.NamesLang != "" {
			form += ", names in " + rec.NamesLang
		}
		fields = append(fields, field{"presentation", form})
		for _, m := range reg.Pointers(rec.Members) {
			fields = append(fields, field{"member", m})
		}
	case glossary.KindTerm:
		fields = append(fields, field{"status", rec.Status})
		for _, a := range rec.Aliases {
			if a.Lang != "" {
				fields = append(fields, field{"alias", fmt.Sprintf("%s (%s)", a.Name, a.Lang)})
			} else {
				fields = append(fields, field{"alias", a.Name})
			}
		}
		if rec.LanguageNeutral {
			fields = append(fields, field{"name", "valid in all languages"})
		}
		if len(rec.Avoid) > 0 {
			fields = append(fields, field{"avoid", strings.Join(rec.Avoid, ", ")})
		}
		for _, r := range rec.References {
			fields = append(fields, field{"reference", r.Type + " " + r.Target})
		}
		for _, p := range set.Pointers(reg, rec.Parents) {
			fields = append(fields, field{"parent", p})
		}
		for _, c := range collections {
			fields = append(fields, field{"collection", c})
		}
		for _, key := range slices.Sorted(maps.Keys(rec.Extra)) {
			fields = append(fields, field{key, extraText(rec.Extra[key])})
		}
	}
	lines = append(lines, "", "  ## Fields ##")
	keyW := 0
	for _, f := range fields {
		keyW = max(keyW, lipgloss.Width(f.key)+1)
	}
	for _, f := range fields {
		value := f.value
		if f.key == "status" {
			value = paint(value)
		}
		lines = append(lines, "  "+textout.Pad(f.key+":", keyW)+" "+value)
	}
	return strings.Join(lines, "\n")
}

// viaText names the reference that brings a referenced entry. Only a term reference has a reach.
func viaText(h glossary.Hit) string {
	switch {
	case h.Via.Kind != glossary.KindTermRef:
		return fmt.Sprintf("via collection reference %s", h.Via.ID)
	case h.Branch:
		return fmt.Sprintf("via reference %s (reach %s, branch of %s)", h.Via.ID, h.Via.Reach, h.Via.Target)
	}
	return fmt.Sprintf("via reference %s (reach %s)", h.Via.ID, cmp.Or(h.Via.Reach, glossary.ReachTerm))
}

// viaData is the `via` object of a hit in --json: the reach is a term reference's alone.
func viaData(h glossary.Hit) pyjson.Obj {
	via := pyjson.O("reference", h.Via.ID)
	if h.Via.Kind == glossary.KindTermRef {
		via.Set("reach", cmp.Or(h.Via.Reach, glossary.ReachTerm))
	}
	via.Set("branch", h.Branch)
	return via
}

// extraText is the value of an extension field: a string as it is, anything else as JSON.
func extraText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	out, err := pyjson.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(out)
}
