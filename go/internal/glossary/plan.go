package glossary

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/diffs"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

// The operations of a change.
const (
	OpAdd     = "add"     // a new line, placed by ID
	OpReplace = "replace" // the line of an existing record gets new content
	OpRemove  = "remove"  // the line of an existing record goes
)

// Change is one line of the register that a write adds, replaces or removes. Entry is the record
// as it will stand (nil for a removal); at is the 1-based line it replaces or removes.
type Change struct {
	Op    string
	ID    string
	Entry *Record
	at    int
}

// Refusal is a reason the write cannot happen. Term names the existing entry in the way when
// there is one.
type Refusal struct {
	Message string
	Term    string
}

// FindingKind says what a finding is about, so that an adapter can treat the kinds apart: a TUI
// holds a write for FindingDependent and for FindingUnknown. The zero value is FindingUnknown, so a
// finding built without a Kind holds the write instead of slipping through as a notice.
type FindingKind int

const (
	FindingUnknown    FindingKind = iota // no Kind set: treated like FindingDependent
	FindingOwn                           // a warning about the own register
	FindingDependent                     // something the plan breaks or changes in another register
	FindingNotChecked                    // something the check could not look at
)

// ImpactFinding is what the dependent check reports about a plan: a warning, or with Blocks a
// refusal. Kind is for adapters; it is not part of the JSON form of the plan.
type ImpactFinding struct {
	Message string
	Handle  string
	Blocks  bool
	Kind    FindingKind
}

// DependentCheck looks at a plan that would change the register and reports what it does to the
// projects that depend on it. The core calls it while it builds a plan and stores the findings in
// the plan; nil means no check.
type DependentCheck func(p *Plan) []ImpactFinding

// Plan is the outcome of a write verb before anything is written: the changes, the refusals and
// the findings of the dependent check. It is data: Obj is its JSON form, which is the `--json`
// output of the verb, so that the CLI and the TUI show the same plan. Apply writes it.
type Plan struct {
	Verb     string
	Scope    string
	File     string
	Changes  []Change
	Refusals []Refusal
	Findings []ImpactFinding
	Applied  bool
	// Terms are the terms an assign brings into a collection, an unassign takes out, or a reference
	// brings, as pointers: the handle, or `handle#id` for a term reference. Nil for every other verb.
	Terms []string

	reg *Register
	set *Set // the registers a plan of the own register reads: hierarchy and enumeration checks, parents
}

func (r *Register) newPlan(verb string) *Plan {
	p := &Plan{Verb: verb, Scope: r.Scope, File: r.File, reg: r}
	if r.File == "" {
		p.refuse("no register declared: the .okf.toml of the root has no [register] table", "")
	}
	return p
}

func (p *Plan) refuse(message, term string) { p.Refusals = append(p.Refusals, Refusal{message, term}) }

// check runs the dependent check on a plan that has changes and no refusal; its findings join the
// warnings the plan already holds.
func (p *Plan) check(c DependentCheck) {
	if c != nil && len(p.Changes) > 0 && len(p.Refusals) == 0 {
		p.Findings = append(p.Findings, c(p)...)
	}
}

// Refused reports whether the plan cannot be applied: a refusal, or a blocking finding.
func (p *Plan) Refused() bool {
	return len(p.Refusals) > 0 || slices.ContainsFunc(p.Findings, func(f ImpactFinding) bool { return f.Blocks })
}

// Warnings are the messages of the findings that do not block.
func (p *Plan) Warnings() []string {
	var out []string
	for _, f := range p.Findings {
		if !f.Blocks {
			out = append(out, f.Message)
		}
	}
	return out
}

// RefusalText is every reason of a refused plan, one per line.
func (p *Plan) RefusalText() string {
	var lines []string
	for _, r := range p.Refusals {
		lines = append(lines, r.Message)
	}
	for _, f := range p.Findings {
		if f.Blocks {
			lines = append(lines, f.Message)
		}
	}
	return strings.Join(lines, "\n")
}

// Text is the new text of the register file. Untouched lines stay byte for byte; a new line goes
// before the first record with a greater ID, or at the end.
func (p *Plan) Text() string {
	lines := strings.SplitAfter(string(p.reg.Data), "\n")
	if n := len(lines); lines[n-1] == "" {
		lines = lines[:n-1]
	}
	before := map[int][]string{} // inserted before this index of lines; len(lines) is the end
	for _, c := range p.Changes {
		switch c.Op {
		case OpAdd:
			at := len(lines)
			if i := slices.IndexFunc(p.reg.Records, func(rec Record) bool { return rec.ID > c.ID }); i >= 0 {
				at = p.reg.Records[i].Line - 1
			}
			before[at] = append(before[at], c.Entry.JSON()+"\n")
		case OpReplace:
			lines[c.at-1] = c.Entry.JSON() + "\n"
		case OpRemove:
			lines[c.at-1] = ""
		}
	}
	for _, adds := range before {
		slices.Sort(adds) // the lines start with the ID: several adds before one line come out in ID order
	}
	if n := len(lines); n > 0 && len(before[n]) > 0 && !strings.HasSuffix(lines[n-1], "\n") {
		lines[n-1] += "\n"
	}
	var b strings.Builder
	for i := 0; i <= len(lines); i++ {
		for _, l := range before[i] {
			b.WriteString(l)
		}
		if i < len(lines) {
			b.WriteString(lines[i])
		}
	}
	return b.String()
}

// Entry is the file of the plan as the write plan of the diffs package holds it: old and new text.
func (p *Plan) Entry() diffs.PlanEntry {
	e := diffs.PlanEntry{Path: p.File}
	if p.reg.Data != nil {
		old := string(p.reg.Data)
		e.Old = &old
	}
	text := p.Text()
	e.New = &text
	return e
}

// Diff is the unified diff of the register file the plan makes; empty when nothing changes.
func (p *Plan) Diff() string {
	var out strings.Builder
	for _, d := range diffs.UnifiedDiffs([]diffs.PlanEntry{p.Entry()}, nil) {
		out.WriteString(d.Diff)
	}
	return out.String()
}

// Apply writes a plan that is not refused, through the atomic write of the diffs package. It
// refuses to write when the register file is no longer the one the plan was made from.
func (p *Plan) Apply(root string) error {
	if p.Refused() {
		return okferr.New(okferr.InvalidInput, p.RefusalText())
	}
	if len(p.Changes) == 0 {
		return nil
	}
	if err := p.drift(root); err != nil {
		return err
	}
	if err := diffs.WritePlan(root, []diffs.PlanEntry{p.Entry()}); err != nil {
		return err
	}
	p.Applied = true
	return nil
}

// applyWith writes the register of a plan that is not refused together with changed documents of the
// root in one write plan: the register file and each document are checked against the text the
// plan was made from first, and nothing is written when one has changed (drift).
func (p *Plan) applyWith(root string, edits []*DocEdit) error {
	if p.Refused() {
		return okferr.New(okferr.InvalidInput, p.RefusalText())
	}
	if err := p.drift(root); err != nil {
		return err
	}
	files, err := docEntries(root, edits)
	if err != nil {
		return err
	}
	if err := diffs.WritePlan(root, append([]diffs.PlanEntry{p.Entry()}, files...)); err != nil {
		return err
	}
	p.Applied = true
	return nil
}

// drift refuses when the register file is no longer the one the plan was made from.
func (p *Plan) drift(root string) error {
	now, err := os.ReadFile(filepath.Join(root, p.File))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !bytes.Equal(now, p.reg.Data) {
		return okferr.Newf(okferr.Drift, "%s changed since the plan was made; nothing written", p.File)
	}
	return nil
}

// Obj is the JSON form of the plan.
func (p *Plan) Obj() pyjson.Obj {
	changes := make([]pyjson.Obj, len(p.Changes))
	for i, c := range p.Changes {
		changes[i] = pyjson.O("op", c.Op, "id", c.ID)
		if c.Entry != nil {
			changes[i].Set("entry", c.Entry.Obj())
		}
	}
	refusals := make([]pyjson.Obj, len(p.Refusals))
	for i, r := range p.Refusals {
		refusals[i] = pyjson.O("message", r.Message)
		if r.Term != "" {
			refusals[i].Set("term", r.Term)
		}
	}
	findings := make([]pyjson.Obj, len(p.Findings))
	for i, f := range p.Findings {
		findings[i] = pyjson.O("message", f.Message, "handle", f.Handle, "blocks", f.Blocks)
	}
	o := pyjson.O("verb", p.Verb, "scope", p.Scope, "file", p.File, "changes", changes)
	if p.Terms != nil {
		o.Set("terms", p.Terms)
	}
	o.Set("refusals", refusals)
	o.Set("findings", findings)
	o.Set("applied", p.Applied)
	return o
}
