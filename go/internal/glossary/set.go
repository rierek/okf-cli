package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// settable are the fields `set` changes on a term. The others of the core schema are system
// fields (id, handle, kind) or the name, which only `rename` changes.
var settable = []string{"summary", "description", "status", "aliases", "language_neutral", "parents", "avoid", "references"}

// PlanSet plans the change of fields of one term of the register: term is a name, alias, handle or
// ID, each assignment `field=value`. All assignments make one replaced line. A list field (aliases,
// avoid, references, parents) takes comma-separated items and is replaced as a whole; an empty
// value empties a list or description. Text fields are normalised as `add` does, and the words of
// new aliases and avoid entries must be free in the register (D101). Status takes only `approved`:
// `draft` is a start value that no verb sets (D74), and there is no other status (D75). New
// parents may not make a cycle, and an approved term needs approved parents (R11). A summary of
// more than three sentences is written with a warning (D76).
func (r *Register) PlanSet(term string, assignments []string, check DependentCheck) *Plan {
	return r.planSet(&Set{Own: r}, term, assignments, check)
}

// planSet is PlanSet over the set: the enumeration values of the term are checked against the
// registers of the set.
func (r *Register) planSet(s *Set, term string, assignments []string, check DependentCheck) *Plan {
	p := r.newPlan("set")
	if len(p.Refusals) > 0 {
		return p
	}
	old, problem := r.pick("term", term, []Kind{KindTerm})
	if problem != "" {
		p.refuse(problem, "")
	}
	vals := p.parseAssignments(assignments)
	if old == nil {
		return p
	}
	rec := *old
	if v, ok := vals["summary"]; ok {
		rec.Summary = p.normSummary(v)
	}
	if v, ok := vals["description"]; ok {
		rec.Description = normDescription(v)
	}
	if v, ok := vals["language_neutral"]; ok {
		switch strings.TrimSpace(v) {
		case "true":
			rec.LanguageNeutral = true
		case "", "false":
			rec.LanguageNeutral = false
		default:
			p.refuse(fmt.Sprintf("language_neutral %q: true or false", v), "")
		}
	}
	if v, ok := vals["status"]; ok {
		switch strings.TrimSpace(v) {
		case StatusApproved:
			rec.Status = StatusApproved
		case StatusDraft:
			p.refuse("status draft: draft is only a start value; a term gets it when it is added and never again", "")
		default:
			p.refuse(fmt.Sprintf("status %q: only approved can be set (the statuses are draft and approved)", v), "")
		}
	}
	if v, ok := vals["aliases"]; ok {
		rec.Aliases = p.normAliases(splitList(v))
	}
	if v, ok := vals["avoid"]; ok {
		rec.Avoid = p.normAvoid(splitList(v))
	}
	if v, ok := vals["references"]; ok {
		rec.References = p.normReferences(splitList(v))
	}
	p.enumValues(s, &rec, vals)
	if v, ok := vals["parents"]; ok {
		rec.Parents = p.normParents(splitList(v), rec.Status, rec.ID)
	} else if rec.Status == StatusApproved && old.Status != StatusApproved {
		p.approvedParents(&rec)
	}
	was := wordsOf(old)
	p.wordRefusals(&rec, func(w word) bool { return !slices.Contains(was, w) })
	if len(p.Refusals) == 0 && rec.JSON() != old.JSON() {
		p.Changes = append(p.Changes, Change{Op: OpReplace, ID: rec.ID, Entry: &rec, at: old.Line})
		if rec.Summary != old.Summary {
			p.warnSummary(&rec)
		}
	}
	p.check(check)
	return p
}

// parseAssignments splits `field=value` assignments into a field map and refuses the ones set may
// not make: a missing `=`, a field twice, a system field, the name, an unknown field.
func (p *Plan) parseAssignments(in []string) map[string]string {
	vals := map[string]string{}
	if len(in) == 0 {
		p.refuse("nothing to set: give field=value", "")
	}
	for _, s := range in {
		field, value, found := strings.Cut(s, "=")
		field = strings.TrimSpace(field)
		f, known := p.reg.schema().Field(KindTerm, field)
		_, twice := vals[field]
		switch {
		case !found || field == "":
			p.refuse(fmt.Sprintf("assignment %q: use field=value", s), "")
		case twice:
			p.refuse(fmt.Sprintf("field %q is given twice", field), "")
		case field == "name":
			p.refuse("name: a name changes only through rename", "")
		case known && f.Ext && f.Type != "enum":
			p.refuse(fmt.Sprintf("field %q: set does not change extension fields, except enumeration fields", field), "")
		case known && f.Ext:
			vals[field] = value
		case known && f.System:
			p.refuse(fmt.Sprintf("%s: a system field the CLI maintains; set never changes it", field), "")
		case !slices.Contains(settable, field):
			p.refuse(fmt.Sprintf("field %q: unknown (fields set changes: %s)", field, strings.Join(settable, ", ")), "")
		default:
			vals[field] = value
		}
	}
	return vals
}

// splitList reads the items of a list value: comma-separated, trimmed, empty items dropped.
func splitList(v string) []string {
	var out []string
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// approvedParents refuses a term that becomes approved while a parent of its own register is a draft.
func (p *Plan) approvedParents(rec *Record) {
	for _, id := range rec.Parents {
		for _, parent := range p.reg.ByID(id) {
			if parent.Kind == KindTerm && parent.Status != StatusApproved {
				p.refuse(fmt.Sprintf("parent %s is draft; an approved term needs an approved parent", p.reg.HandleOf(parent)+"#"+id), "")
			}
		}
	}
}
