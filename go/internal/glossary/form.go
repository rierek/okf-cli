package glossary

import (
	"maps"
	"slices"

	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

// fieldOrder is the one order of the core fields in a record: the field lists of the core schema
// (core-schema.toml, embedded in the binary) read in sequence, each key at its first place. The
// ordered form, `show` and the register lines all follow it; `Record` reads exactly these keys.
var fieldOrder = []string{"id", "handle", "kind", "name", "aliases", "language_neutral", "summary", "description",
	"status", "parents", "avoid", "references", "members", "form", "names_lang", "target", "reach"}

// AliasObjs are the aliases of a record in their JSON form: name, and language when set. A record
// without alias gives an empty list, which a caller may print where Obj leaves the field out.
func (rec *Record) AliasObjs() []pyjson.Obj {
	aliases := make([]pyjson.Obj, len(rec.Aliases))
	for i, a := range rec.Aliases {
		aliases[i] = pyjson.O("name", a.Name)
		if a.Lang != "" {
			aliases[i].Set("lang", a.Lang)
		}
	}
	return aliases
}

// Obj is the one ordered form of a record: the core fields in fieldOrder, then the fields of the
// project extension by name; empty fields are absent. `show` and the writer both use it.
func (rec *Record) Obj() pyjson.Obj {
	aliases := rec.AliasObjs()
	references := make([]pyjson.Obj, len(rec.References))
	for i, r := range rec.References {
		references[i] = pyjson.O("type", r.Type, "target", r.Target)
	}
	values := map[string]struct {
		value   any
		present bool
	}{
		"id":               {rec.ID, true},
		"handle":           {rec.Handle, rec.Handle != ""},
		"kind":             {string(rec.Kind), true},
		"name":             {rec.Name, rec.Name != ""},
		"aliases":          {aliases, len(aliases) > 0},
		"language_neutral": {true, rec.LanguageNeutral},
		"summary":          {rec.Summary, rec.Summary != ""},
		"description":      {rec.Description, rec.Description != ""},
		"status":           {rec.Status, rec.Status != ""},
		"parents":          {rec.Parents, len(rec.Parents) > 0},
		"avoid":            {rec.Avoid, len(rec.Avoid) > 0},
		"references":       {references, len(references) > 0},
		"members":          {rec.Members, rec.Members != nil}, // a held `[]` is kept: an empty collection must not lose the required key
		"form":             {rec.Form, rec.Form != ""},
		"names_lang":       {rec.NamesLang, rec.NamesLang != ""},
		"target":           {rec.Target, rec.Target != ""},
		"reach":            {rec.Reach, rec.Reach != ""},
	}
	var o pyjson.Obj
	for _, key := range fieldOrder {
		if v := values[key]; v.present {
			o = append(o, pyjson.Field{Key: key, Value: v.value})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(rec.Extra)) {
		o = append(o, pyjson.Field{Key: key, Value: rec.Extra[key]})
	}
	return o
}

// JSON is the register line of the record, without the newline: the ordered form written as
// Python's json.dumps does, the way the lines of a register are written by hand and by the lab.
func (rec *Record) JSON() string {
	line, err := pyjson.Marshal(rec.Obj())
	if err != nil {
		panic(err) // the ordered form holds only strings, bools, lists, objects and decoded JSON
	}
	return string(line)
}
