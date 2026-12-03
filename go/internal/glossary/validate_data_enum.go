package glossary

import (
	"fmt"
	"strings"
)

// enums checks the values of the enumeration fields against their origin terms, as they are now
// (R26): a value that was deleted or moved out of the subtree, a foreign draft, a status the field
// filters out, and a value on a foreign term this register does not reference are errors. A
// status change of the origin term is no finding. An origin register the host does not give is a
// note; its values stay unchecked.
func (d *dataCheck) enums() {
	var set *Set
	spaces := map[string]enumSpace{}
	for i := range d.reg.Records {
		rec := &d.reg.Records[i]
		for _, f := range d.env.Schema.Kinds[rec.Kind] {
			value, _ := rec.Extra[f.Name].(string)
			if f.Type != "enum" || value == "" {
				continue
			}
			if set == nil {
				var err error
				if set, err = d.others(); err != nil {
					return
				}
			}
			key := string(rec.Kind) + "." + f.Name
			sp, ok := spaces[key]
			if !ok {
				sp = set.enumSpace(f)
				spaces[key] = sp
				if sp.missing != "" {
					d.env.Note(fmt.Sprintf("field %s: register %s, the origin of its values, is not available on this host: its values are not checked", f.Name, sp.missing))
				}
			}
			if sp.missing != "" {
				continue
			}
			if why := set.enumWhyOf(f, sp, value); why.Raw != "" {
				d.err(rec, fmt.Sprintf("has the field %s, whose value is not allowed: %s", f.Name, why.Plain), enumFix(set, f))
			}
		}
	}
}

// enumFix names the values the field allows, and where the schema takes them from.
func enumFix(set *Set, f Field) string {
	words := "children"
	if f.enumDepth() == "descendants" {
		words = "descendants"
	}
	source := fmt.Sprintf("the schema takes the values from the %s of %s (enum_from)", words, f.EnumFrom)
	allowed, _ := set.Allowed(f)
	if len(allowed) == 0 {
		return fmt.Sprintf("clear %s, or add terms below %s first; %s", f.Name, f.EnumFrom, source)
	}
	return fmt.Sprintf("set %s to one of %s; %s", f.Name, strings.Join(allowed, ", "), source)
}
