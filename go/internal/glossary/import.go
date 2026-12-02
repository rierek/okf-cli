package glossary

import (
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
// would refuse is skipped with its reasons and the term in the way; an entry that repeats an
// earlier one of the same file is skipped like one that repeats a term of the register. A line
// the reader cannot read is skipped too. The plan holds every term at once.
func (r *Register) PlanImport(text string, check DependentCheck) *Import {
	shape, entries, bad := parseMarkdown(text)
	imp := &Import{Plan: r.newPlan("import"), Shape: shape}
	p := imp.Plan
	if len(p.Refusals) > 0 {
		return imp
	}
	if len(entries) == 0 && len(bad) == 0 {
		p.refuse("no entries of a known shape (bullets, table, linked) in the file", "")
		return imp
	}
	for _, b := range bad {
		imp.Skipped = append(imp.Skipped, Skipped{Line: b.line, Reason: "unreadable line: " + b.text})
	}
	// view is the register as the import leaves it so far: PlanAdd checks each entry against the
	// terms of the register and the entries taken before it.
	view := *r
	view.Records = slices.Clone(r.Records)
	hasParent := func(q string) bool { _, problem := view.parent(q, StatusDraft); return problem == "" }
	take := func(e mdEntry) {
		in := NewTerm{Name: e.name, Summary: e.short, Description: e.long, Aliases: e.aliases, Avoid: e.avoid}
		if e.link != "" {
			in.References = []string{"documentation=" + e.link}
		}
		note := ""
		if e.belongs != "" {
			if _, problem := view.parent(e.belongs, StatusDraft); problem != "" {
				note = "left out: " + problem
			} else {
				in.Parents = []string{e.belongs}
			}
		}
		sub := view.PlanAdd(in, nil)
		if len(sub.Refusals) > 0 {
			s := Skipped{Line: e.line, Name: e.name, Term: sub.Refusals[0].Term}
			var reasons []string
			for _, ref := range sub.Refusals {
				reasons = append(reasons, ref.Message)
			}
			s.Reason = strings.Join(reasons, "; ")
			imp.Skipped = append(imp.Skipped, s)
			return
		}
		c := sub.Changes[0]
		p.Changes = append(p.Changes, c)
		at, _ := slices.BinarySearchFunc(view.Records, c.ID, func(rec Record, id string) int { return strings.Compare(rec.ID, id) })
		view.Records = slices.Insert(view.Records, at, *c.Entry)
		imp.Imported = append(imp.Imported, Imported{Line: e.line, Name: e.name, ID: c.ID, Handle: c.Entry.Handle, Note: note})
	}
	// An entry waits for its parent when the parent comes later in the file; once a round takes
	// nothing new, the rest go in without it.
	pending, final := entries, false
	for len(pending) > 0 {
		var waiting []mdEntry
		for _, e := range pending {
			if !final && e.belongs != "" && !hasParent(e.belongs) {
				waiting = append(waiting, e)
			} else {
				take(e)
			}
		}
		final = len(waiting) == len(pending)
		pending = waiting
	}
	slices.SortFunc(imp.Imported, func(a, b Imported) int { return a.Line - b.Line })
	slices.SortStableFunc(imp.Skipped, func(a, b Skipped) int { return a.Line - b.Line })
	p.check(check)
	return imp
}
