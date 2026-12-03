package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// Imported is an entry of the Markdown file that the plan makes a term. Note tells what the
// import left out of it.
type Imported struct {
	Line   int
	Name   string
	ID     string
	Handle string
	Note   string
}

// Skipped is a line of the Markdown file that becomes no term: an entry that PlanAdd refuses
// (Name is set, Term names the existing term in the way) or a line in the zone that matches no
// shape (Name is empty).
type Skipped struct {
	Line   int
	Name   string
	Reason string
	Term   string
}

// Import is the outcome of `import` before anything is written: the plan that adds the terms
// (Plan.Verb is "import"), the shape the file was read in, and what happened to each line.
type Import struct {
	Plan     *Plan
	Shape    string
	Imported []Imported
	Skipped  []Skipped
}

// PlanImport plans the take-over of a Markdown glossary (R32, R33): one draft term per entry,
// each planned like `add` (PlanAdd, so the same field and word rules, D101). An entry that add
// would refuse is skipped with its reasons and the term in the way; the first entry of the file
// wins over a later one that repeats its words. A line the reader cannot read is skipped too, and
// so is an entry of another shape than the one the file is read in. A parent (`gehört zu`) is
// set after all terms exist, so it may come later in the file. The plan holds every term at once.
func (r *Register) PlanImport(text string, check DependentCheck) *Import {
	shape, entries, bad, lost := parseMarkdown(text)
	imp := &Import{Plan: r.newPlan("import"), Shape: shape}
	p := imp.Plan
	if len(p.Refusals) > 0 {
		return imp
	}
	if len(entries) == 0 {
		msg := "no entries of a known shape (bullets, table, linked) in the file"
		for _, b := range bad {
			msg += fmt.Sprintf("\nunreadable line %d: %s", b.line, b.text)
		}
		p.refuse(msg, "")
		return imp
	}
	for _, b := range bad {
		imp.Skipped = append(imp.Skipped, Skipped{Line: b.line, Reason: "unreadable line: " + b.text})
	}
	for _, l := range lost {
		imp.Skipped = append(imp.Skipped, Skipped{Line: l.line, Name: l.name, Reason: fmt.Sprintf("entry of shape %s; file read as %s", l.shape, shape)})
	}
	// view is the register as the import leaves it so far: PlanAdd checks each entry against the
	// terms of the register and the entries taken before it.
	view := *r
	view.Records = slices.Clone(r.Records)
	var taken []mdEntry // parallel to p.Changes and imp.Imported
	for _, e := range entries {
		in := NewTerm{Name: e.name, Summary: e.short, Description: e.long, Aliases: e.aliases, Avoid: e.avoid}
		if e.link != "" {
			in.References = []string{"documentation=" + e.link}
		}
		sub := (&Set{Own: &view}).PlanAdd(in, nil)
		if len(sub.Refusals) > 0 {
			s := Skipped{Line: e.line, Name: e.name}
			var reasons []string
			for _, ref := range sub.Refusals {
				reasons = append(reasons, ref.Message)
				if s.Term == "" {
					s.Term = ref.Term
				}
			}
			s.Reason = strings.Join(reasons, "; ")
			imp.Skipped = append(imp.Skipped, s)
			continue
		}
		c := sub.Changes[0]
		p.Changes = append(p.Changes, c)
		at, _ := slices.BinarySearchFunc(view.Records, c.ID, func(rec Record, id string) int { return strings.Compare(rec.ID, id) })
		view.Records = slices.Insert(view.Records, at, *c.Entry)
		imp.Imported = append(imp.Imported, Imported{Line: e.line, Name: e.name, ID: c.ID, Handle: c.Entry.Handle})
		taken = append(taken, e)
	}
	for i, e := range taken {
		if e.belongs == "" {
			continue
		}
		rec := p.Changes[i].Entry
		parent, problem := view.pick("parent", e.belongs, []Kind{KindTerm, KindTermRef})
		if problem == "" && view.descendsFrom(parent.ID, rec.ID) {
			problem = fmt.Sprintf("parent %q: would make a loop", e.belongs)
		}
		if problem != "" {
			imp.Imported[i].Note = "left out: " + problem
			continue
		}
		rec.Parents = []string{parent.ID}
		view.ByID(rec.ID)[0].Parents = rec.Parents
	}
	slices.SortStableFunc(imp.Skipped, func(a, b Skipped) int { return a.Line - b.Line })
	p.check(check)
	return imp
}

// descendsFrom reports whether the term with ID id is the term with ID ancestor or lies below it.
func (r *Register) descendsFrom(id, ancestor string) bool {
	for range len(r.Records) + 1 {
		if id == ancestor {
			return true
		}
		recs := r.ByID(id)
		if len(recs) == 0 || len(recs[0].Parents) == 0 {
			return false
		}
		id = recs[0].Parents[0]
	}
	return false
}
