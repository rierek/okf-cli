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
				d.err(&group[live], fmt.Sprintf("uses the ID %s, which belonged to an entry that was removed (%s) and is never reused", group[live].ID, where), "give this entry another unused ID, or restore the removed entry's line")
			} else {
				d.err(&group[0], fmt.Sprintf("shares the ID %s with another entry (%s)", group[0].ID, where), "give one of the entries another unused ID")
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
				d.err(rec, fmt.Sprintf("is approved, but its parent term %s is still a draft", d.label(parent)), fmt.Sprintf("approve %s first, or set this term back to draft", d.label(parent)))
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
				d.err(byID[p], "is part of a loop of parent links: "+strings.Join(names, " -> "), "remove one parent link in the loop")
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
// and avoid entries of all terms, the term itself included, whatever the language. The rule is
// the one `add` refuses by: wordsOf lists the words of a term, sameWord compares them. A term
// held on two lines of one ID counts once. One finding names every place of a word.
func (d *dataCheck) words() {
	type place struct {
		term *Record
		word
	}
	var groups [][]place
	ids, byID := d.terms()
	for _, id := range ids {
		for _, w := range wordsOf(byID[id]) {
			if w.text == "" {
				continue
			}
			i := slices.IndexFunc(groups, func(g []place) bool { return sameWord(g[0].text, w.text) })
			if i < 0 {
				groups = append(groups, []place{{byID[id], w}})
			} else {
				groups[i] = append(groups[i], place{byID[id], w})
			}
		}
	}
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		parts := make([]string, len(g))
		for i, p := range g {
			parts[i] = fmt.Sprintf("%s %q of %s", p.kind, p.text, d.label(p.term))
		}
		d.err(g[0].term, "shares a word with other places in the register, but every word may belong to one term only: "+strings.Join(parts, "; "), "change or remove one of the names, aliases or avoid words so each is used once")
	}
}
