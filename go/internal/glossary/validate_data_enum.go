package glossary

import "fmt"

// enums checks the values of the enumeration fields against their origin terms, as they are now
// (R26): a value that was deleted or moved out of the subtree, a foreign draft, a status the field
// filters out, and a value on a foreign term this register does not reference are errors. A
// status change of the origin term is no finding. An origin register the host does not give is a
// note; its values stay unchecked.
func (d *dataCheck) enums() error {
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
				if set, err = OpenAll(d.env.Root); err != nil {
					return err
				}
				for _, n := range set.Notes {
					d.env.Note(n)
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
			if why := set.enumProblem(f, sp, value); why != "" {
				d.err(rec, "%s: %s", f.Name, why)
			}
		}
	}
	return nil
}
