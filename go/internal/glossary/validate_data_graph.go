package glossary

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// identity reports an ID that two lines hold, and an ID that a line holds again after a tombstone
// took it. The register is sorted by ID, so the lines of one ID are adjacent.
func (d *dataCheck) identity() {
	recs := d.reg.Records
	for i := 0; i < len(recs); {
		j := i + 1
		for j < len(recs) && recs[j].ID == recs[i].ID {
			j++
		}
		if group := recs[i:j]; len(group) > 1 {
			lines := make([]string, len(group))
			for k, rec := range group {
				lines[k] = strconv.Itoa(rec.Line)
			}
			where := "lines " + strings.Join(lines, ", ")
			removed := slices.IndexFunc(group, func(r Record) bool { return r.Kind == KindRemoved })
			live := slices.IndexFunc(group, func(r Record) bool { return r.Kind != KindRemoved })
			if removed >= 0 && live >= 0 {
				d.err(&group[live], "ID %s is the ID of a removed entry (%s) and is never given out again", group[live].ID, where)
			} else {
				d.err(&group[0], "duplicate ID %s on %s", group[0].ID, where)
			}
		}
		i = j
	}
}

// terms are the terms of the register in ID order, and each by ID (the first of an ID held twice).
func (d *dataCheck) terms() (ids []string, byID map[string]*Record) {
	byID = map[string]*Record{}
	for i := range d.reg.Records {
		rec := &d.reg.Records[i]
		if rec.Kind != KindTerm {
			continue
		}
		if _, dup := byID[rec.ID]; !dup {
			ids = append(ids, rec.ID)
			byID[rec.ID] = rec
		}
	}
	return ids, byID
}

// hierarchy reports an approved term under a draft parent, and every cycle of parent links within
// the register. A parent that is no term of the register (a term reference, a pointer the data
// check reports) has no parents in the register and ends a path. A cycle is reported as long as
// it exists; the write verbs do not read this check, so a cycle never blocks a write.
func (d *dataCheck) hierarchy() {
	ids, byID := d.terms()
	for _, id := range ids {
		rec := byID[id]
		for _, p := range rec.Parents {
			if parent := byID[p]; parent != nil && rec.Status == "approved" && parent.Status == "draft" {
				d.err(rec, "approved but its parent %s is draft", d.label(parent))
			}
		}
	}
	const (
		onPath = 1
		done   = 2
	)
	state := map[string]int{}
	var path []string
	var walk func(id string)
	walk = func(id string) {
		state[id] = onPath
		path = append(path, id)
		for _, p := range byID[id].Parents {
			if byID[p] == nil {
				continue
			}
			switch state[p] {
			case 0:
				walk(p)
			case onPath:
				loop := path[slices.Index(path, p):]
				names := make([]string, 0, len(loop)+1)
				for _, member := range append(slices.Clone(loop), p) {
					names = append(names, d.label(byID[member]))
				}
				d.err(byID[p], "hierarchy cycle: %s", strings.Join(names, " -> "))
			}
		}
		path = path[:len(path)-1]
		state[id] = done
	}
	for _, id := range ids {
		if state[id] == 0 {
			walk(id)
		}
	}
}

// words reports a word that more than one place in the register holds: over the names, aliases
// and avoid entries of all terms, the term itself included, whatever the language. Words are
// equal when they have the same slug, which also makes them case-blind; a word with no slug
// (no letter or digit) is compared by its lower-case spelling.
func (d *dataCheck) words() {
	type place struct {
		term *Record
		role string
		word string
	}
	var keys []string
	places := map[string][]place{}
	add := func(term *Record, role, word string) {
		if word == "" {
			return
		}
		key := Slug(word)
		if key == "" {
			key = strings.ToLower(word)
		}
		if _, seen := places[key]; !seen {
			keys = append(keys, key)
		}
		places[key] = append(places[key], place{term, role, word})
	}
	for i := range d.reg.Records {
		term := &d.reg.Records[i]
		if term.Kind != KindTerm {
			continue
		}
		add(term, "name", term.Name)
		for _, a := range term.Aliases {
			add(term, "alias", a.Name)
		}
		for _, w := range term.Avoid {
			add(term, "avoid", w)
		}
	}
	for _, key := range keys {
		if len(places[key]) < 2 {
			continue
		}
		parts := make([]string, len(places[key]))
		for i, p := range places[key] {
			parts[i] = fmt.Sprintf("%s %q of %s", p.role, p.word, d.label(p.term))
		}
		d.err(places[key][0].term, "word clash: %s", strings.Join(parts, "; "))
	}
}
