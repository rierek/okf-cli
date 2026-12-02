package glossary

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// ObjField is one key and value of an Obj.
type ObjField struct {
	Key   string
	Value any
}

// Obj is an ordered JSON object, the form every core value takes toward an adapter: the register
// line, the `entry` that show prints and the plan of a write all come out of it. A value is a
// string, bool, []string, Obj, []Obj, or plain decoded JSON (the fields of a schema extension).
type Obj []ObjField

func (o *Obj) put(key string, value any, present bool) {
	if present {
		*o = append(*o, ObjField{key, value})
	}
}

// fieldOrder is the one order of the core fields in a record: the field lists of the core schema
// (core-schema.toml of the glossary lab) read in sequence, each key at its first place. The
// ordered form, `show` and the register lines all follow it; coreFields is the same list.
var fieldOrder = []string{"id", "handle", "kind", "name", "aliases", "language_neutral", "summary", "description",
	"status", "parents", "avoid", "references", "members", "form", "names_lang", "target", "reach"}

// Obj is the one ordered form of a record: the core fields in fieldOrder, then the fields of the
// project extension by name; empty fields are absent. `show` and the writer both use it.
func (rec *Record) Obj() Obj {
	aliases := make([]Obj, len(rec.Aliases))
	for i, a := range rec.Aliases {
		aliases[i] = Obj{{"name", a.Name}}
		if a.Lang != "" {
			aliases[i] = append(aliases[i], ObjField{"lang", a.Lang})
		}
	}
	references := make([]Obj, len(rec.References))
	for i, r := range rec.References {
		references[i] = Obj{{"type", r.Type}, {"target", r.Target}}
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
		"members":          {rec.Members, len(rec.Members) > 0 || rec.Kind == KindCollection}, // required: an empty collection keeps `[]`
		"form":             {rec.Form, rec.Form != ""},
		"names_lang":       {rec.NamesLang, rec.NamesLang != ""},
		"target":           {rec.Target, rec.Target != ""},
		"reach":            {rec.Reach, rec.Reach != ""},
	}
	var o Obj
	for _, key := range fieldOrder {
		o.put(key, values[key].value, values[key].present)
	}
	for _, key := range slices.Sorted(maps.Keys(rec.Extra)) {
		o.put(key, rec.Extra[key], true)
	}
	return o
}

// JSON is the register line of the record, without the newline: the ordered form written as
// Python's json.dumps does, the way the lines of a register are written by hand and by the lab.
func (rec *Record) JSON() string {
	var buf bytes.Buffer
	encode(&buf, rec.Obj())
	return buf.String()
}

// encode writes v as JSON with the separators `, ` and `: ` and non-ASCII text as it is.
func encode(buf *bytes.Buffer, v any) {
	switch x := v.(type) {
	case Obj:
		buf.WriteByte('{')
		for i, f := range x {
			if i > 0 {
				buf.WriteString(", ")
			}
			encode(buf, f.Key)
			buf.WriteString(": ")
			encode(buf, f.Value)
		}
		buf.WriteByte('}')
	case []Obj:
		list(buf, len(x), func(i int) any { return x[i] })
	case []string:
		list(buf, len(x), func(i int) any { return x[i] })
	case []any:
		list(buf, len(x), func(i int) any { return x[i] })
	case map[string]any:
		o := make(Obj, 0, len(x))
		for _, k := range slices.Sorted(maps.Keys(x)) {
			o = append(o, ObjField{k, x[k]})
		}
		encode(buf, o)
	default:
		var one bytes.Buffer
		enc := json.NewEncoder(&one)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			panic(err) // a decoded JSON value or a Go string always encodes
		}
		buf.WriteString(strings.TrimSuffix(one.String(), "\n"))
	}
}

func list(buf *bytes.Buffer, n int, at func(int) any) {
	buf.WriteByte('[')
	for i := range n {
		if i > 0 {
			buf.WriteString(", ")
		}
		encode(buf, at(i))
	}
	buf.WriteByte(']')
}
