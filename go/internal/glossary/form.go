package glossary

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// Field is one key and value of an Obj.
type Field struct {
	Key   string
	Value any
}

// Obj is an ordered JSON object, the form every core value takes toward an adapter: the register
// line, the `entry` that show prints and the plan of a write all come out of it. A value is a
// string, bool, []string, Obj, []Obj, or plain decoded JSON (the fields of a schema extension).
type Obj []Field

func (o *Obj) put(key string, value any, present bool) {
	if present {
		*o = append(*o, Field{key, value})
	}
}

// Obj is the one ordered form of a record: the core fields in schema order, then the fields of
// the project extension by name; empty fields are absent. `show` and the writer both use it.
func (rec *Record) Obj() Obj {
	var o Obj
	o.put("id", rec.ID, true)
	o.put("handle", rec.Handle, rec.Handle != "")
	o.put("kind", string(rec.Kind), true)
	o.put("name", rec.Name, rec.Name != "")
	aliases := make([]Obj, len(rec.Aliases))
	for i, a := range rec.Aliases {
		aliases[i] = Obj{{"name", a.Name}}
		if a.Lang != "" {
			aliases[i] = append(aliases[i], Field{"lang", a.Lang})
		}
	}
	o.put("aliases", aliases, len(aliases) > 0)
	o.put("language_neutral", true, rec.LanguageNeutral)
	o.put("summary", rec.Summary, rec.Summary != "")
	o.put("description", rec.Description, rec.Description != "")
	o.put("status", rec.Status, rec.Status != "")
	o.put("parents", rec.Parents, len(rec.Parents) > 0)
	o.put("avoid", rec.Avoid, len(rec.Avoid) > 0)
	references := make([]Obj, len(rec.References))
	for i, r := range rec.References {
		references[i] = Obj{{"type", r.Type}, {"target", r.Target}}
	}
	o.put("references", references, len(references) > 0)
	o.put("form", rec.Form, rec.Form != "")
	o.put("names_lang", rec.NamesLang, rec.NamesLang != "")
	o.put("members", rec.Members, len(rec.Members) > 0)
	o.put("target", rec.Target, rec.Target != "")
	o.put("reach", rec.Reach, rec.Reach != "")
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
			o = append(o, Field{k, x[k]})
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
