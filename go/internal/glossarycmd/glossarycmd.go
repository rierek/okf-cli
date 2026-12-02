// Package glossarycmd is the `glossary` command: the CLI adapter on the register core (package
// glossary). It parses the command line, forwards the notes of the core to the call-note path and
// prints text or the envelope data; the register logic lives in the core.
package glossarycmd

import (
	"fmt"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/glossary"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

var handlers = map[string]cli.Handler{"show": runShow}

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
			cli.JSON(),
		},
	}}
}

// runShow is `glossary show`: the core finds, this prints. Notes of the core go out through the
// call-note path before the answer, a stderr line in text mode and a `warnings` entry in --json.
func runShow(root string, a *cli.Args) (any, error) {
	set, err := glossary.OpenAll(root)
	if err != nil {
		return nil, err
	}
	res := set.Lookup(a.String("name"), a.Bool("available"))
	for _, note := range slices.Concat(set.Own.Notes, set.Notes, res.Notes) {
		envelope.Note(note)
	}
	data := showData(res)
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
		return nil, okferr.WithResult(okferr.NotFound, fmt.Sprintf("no hit for %q in %s", a.String("name"), where), data)
	}
	if a.JSON {
		return data, nil
	}
	stdio.Print(showText(res))
	return nil, nil
}

func showData(res glossary.Result) envelope.Obj {
	hits := make([]envelope.Obj, 0, len(res.Hits))
	for _, h := range res.Hits {
		hit := envelope.O("handle", h.Handle, "id", h.Record.ID, "kind", string(h.Record.Kind),
			"scope", h.Scope, "origin", h.Origin, "match", string(h.Match), "entry", entryObj(h.Record))
		if h.Record.Kind == glossary.KindTerm {
			hit.Set("parents", pointers(h.Register, h.Record.Parents))
		}
		hits = append(hits, hit)
	}
	removed := make([]envelope.Obj, 0, len(res.Removed))
	for _, rec := range res.Removed {
		removed = append(removed, envelope.O("scope", rec.Scope, "id", rec.ID))
	}
	return envelope.O("hits", hits, "removed", removed)
}

// pointers shows in-register IDs as handles; an ID without an entry stays as it is.
func pointers(reg *glossary.Register, ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		if shown, ok := reg.Pointer(id); ok {
			out[i] = shown
		} else {
			out[i] = id + " (unresolved)"
		}
	}
	return out
}

// entryObj is the record as the register holds it: core fields in schema order, then the fields of
// the project extension by name; empty fields are absent.
func entryObj(rec *glossary.Record) envelope.Obj {
	var o envelope.Obj
	put := func(key string, value any, present bool) {
		if present {
			o.Set(key, value)
		}
	}
	put("id", rec.ID, true)
	put("handle", rec.Handle, rec.Handle != "")
	put("kind", string(rec.Kind), true)
	put("name", rec.Name, rec.Name != "")
	aliases := make([]envelope.Obj, len(rec.Aliases))
	for i, a := range rec.Aliases {
		aliases[i] = envelope.O("name", a.Name)
		if a.Lang != "" {
			aliases[i].Set("lang", a.Lang)
		}
	}
	put("aliases", aliases, len(aliases) > 0)
	put("summary", rec.Summary, rec.Summary != "")
	put("description", rec.Description, rec.Description != "")
	put("status", rec.Status, rec.Status != "")
	put("parents", rec.Parents, len(rec.Parents) > 0)
	put("avoid", rec.Avoid, len(rec.Avoid) > 0)
	put("language_neutral", true, rec.LanguageNeutral)
	references := make([]envelope.Obj, len(rec.References))
	for i, r := range rec.References {
		references[i] = envelope.O("type", r.Type, "target", r.Target)
	}
	put("references", references, len(references) > 0)
	put("form", rec.Form, rec.Form != "")
	put("names_lang", rec.NamesLang, rec.NamesLang != "")
	put("members", rec.Members, len(rec.Members) > 0)
	put("target", rec.Target, rec.Target != "")
	put("reach", rec.Reach, rec.Reach != "")
	for _, key := range sortedKeys(rec.Extra) {
		o.Set(key, rec.Extra[key])
	}
	return o
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// showText is the text answer: one block per hit, or the removed IDs.
func showText(res glossary.Result) string {
	var sb strings.Builder
	for _, rec := range res.Removed {
		fmt.Fprintf(&sb, "%s:%s  removed (tombstone): the entry left register %s; its ID is never given out again\n", rec.Scope, rec.ID, rec.Scope)
	}
	blocks := make([]string, len(res.Hits))
	for i, h := range res.Hits {
		blocks[i] = hitText(h.Register, h)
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

func hitText(reg *glossary.Register, h glossary.Hit) string {
	rec := h.Record
	var lines []string
	add := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	if rec.Kind == glossary.KindTermRef {
		add("%s  %s  [%s]", rec.ID, rec.Kind, h.Origin)
		add("  reference to %s (reach %s)", rec.Target, rec.Reach)
		return strings.Join(lines, "\n")
	}
	add("%s#%s  %s  [%s]", h.Handle, rec.ID, rec.Kind, h.Origin)
	if rec.Summary != "" {
		add("  %s — %s", rec.Name, rec.Summary)
	} else {
		add("  %s", rec.Name)
	}
	if rec.Description != "" {
		add("  description: %s", rec.Description)
	}
	switch rec.Kind {
	case glossary.KindColRef:
		add("  collection reference to %s", rec.Target)
	case glossary.KindCollection:
		form := rec.Form
		if rec.NamesLang != "" {
			form += ", names in " + rec.NamesLang
		}
		add("  presentation: %s", form)
		for _, m := range pointers(reg, rec.Members) {
			add("  member: %s", m)
		}
	case glossary.KindTerm:
		add("  status: %s", rec.Status)
		for _, a := range rec.Aliases {
			if a.Lang != "" {
				add("  alias: %s (%s)", a.Name, a.Lang)
			} else {
				add("  alias: %s", a.Name)
			}
		}
		if rec.LanguageNeutral {
			add("  name: valid in all languages")
		}
		if len(rec.Avoid) > 0 {
			add("  avoid: %s", strings.Join(rec.Avoid, ", "))
		}
		for _, r := range rec.References {
			add("  reference: %s %s", r.Type, r.Target)
		}
		for _, p := range pointers(reg, rec.Parents) {
			add("  parent: %s", p)
		}
		for _, key := range sortedKeys(rec.Extra) {
			add("  %s: %s", key, extraText(rec.Extra[key]))
		}
	}
	return strings.Join(lines, "\n")
}

// extraText is the value of an extension field: a string as it is, anything else as JSON.
func extraText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	out, err := envelope.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(out)
}
