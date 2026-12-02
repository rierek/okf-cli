package glossary

import (
	"cmp"
	"fmt"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

// RemovePlan is the plan of `remove` (R47, D80): the tombstone that replaces the entry, or the
// refusals that name every use. Report is the impact report that decided it; nil when the plan was
// refused before an entry was found (a foreign entry, no register).
type RemovePlan struct {
	*Plan
	Report *ImpactReport
}

// PlanRemove plans removing a term, collection, term reference or collection reference of the own
// register (R47, D80, D81, D83). The set is the one OpenHost returned: the refusal comes straight
// from Impact, so every use that `impact` lists on the host is a refusal that names the place, and
// nothing else is. A removed entry leaves the tombstone `{id, kind: "removed"}` and nothing else
// changes: no pointer is rewritten and no `avoid` entry written. An entry that several registers
// answer to is an invalid-input error that lists every hit (R1); an entry of another register is
// refused. Unchecked registers and documents are in the report, never a reason to refuse (D51, D103).
func (s *Set) PlanRemove(root, query string) (*RemovePlan, error) {
	rp := &RemovePlan{Plan: s.Own.newPlan("remove")}
	p := rp.Plan
	if len(p.Refusals) > 0 {
		return rp, nil
	}
	target, notes, err := s.ImpactTarget(query)
	if err != nil {
		return nil, err
	}
	if target.Register != s.Own {
		p.refuse(fmt.Sprintf("%s is an entry of register %s: remove it there, or remove the reference of this register", pointerOf(target), target.Scope), "")
		return rp, nil
	}
	if target.Match == MatchAvoid { // the entry that holds the name is the one to use, not the one to remove
		p.refuse(fmt.Sprintf("%q is a discouraged name of %s: name the entry by its handle or ID", query, pointerOf(target)), "")
		return rp, nil
	}
	rp.Report, err = s.Impact(root, target)
	if err != nil {
		return nil, err
	}
	rp.Report.Notes = append(rp.Report.Notes, notes...)
	for _, u := range rp.Report.Uses {
		text := fmt.Sprintf("%s is used: %s  %s  %s  field %s", pointerOf(target), u.Kind, u.Register, u.Entry, u.Field)
		if u.Route != "" {
			text += "  (" + u.Route + ")"
		}
		p.refuse(text, u.Entry)
	}
	if len(p.Refusals) == 0 {
		tombstone := Record{ID: target.Record.ID, Kind: KindRemoved, Scope: s.Own.Scope}
		p.Changes = append(p.Changes, Change{Op: OpReplace, ID: tombstone.ID, Entry: &tombstone, at: target.Record.Line})
	}
	return rp, nil
}

// pointerOf is how a hit is named: `handle#id`, `scope#id` for a reference, which has no handle.
func pointerOf(h Hit) string { return cmp.Or(h.Handle, h.Scope) + "#" + h.Record.ID }

// Target is the pointer of the entry the plan removes; "" when no entry was found.
func (rp *RemovePlan) Target() string {
	if rp.Report == nil {
		return ""
	}
	return pointerOf(rp.Report.Target)
}

// RefusalText is the refusals followed by what was not checked.
func (rp *RemovePlan) RefusalText() string {
	text := rp.Plan.RefusalText()
	if rp.Report != nil && len(rp.Report.NotChecked) > 0 {
		text += "\nnot checked: " + strings.Join(rp.Report.NotChecked, "; ")
	}
	return text
}

// Obj is the JSON form of the plan: that of the register plan and the impact report that decided
// it (target, uses, not_checked).
func (rp *RemovePlan) Obj() pyjson.Obj {
	o := rp.Plan.Obj()
	if rp.Report != nil {
		o.Set("impact", rp.Report.Obj())
	}
	return o
}
