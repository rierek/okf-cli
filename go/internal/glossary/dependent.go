package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// NewDependentCheck is the DependentCheck of the write verbs (R14, D64): it looks at the registers
// the host gives (OpenHost) and reports what the plan breaks or changes there. The host is opened
// once, at the first plan that can touch a dependent, and read only: a plan is applied to a copy of
// the own register (afterPlan), so the Set stays as Impact needs it. A finding never blocks.
//
// What it looks at, per plan:
//   - reach: what the collections, collection references and term references of every other register
//     reach, before and after (adds, parent, status, member and reach changes);
//   - enumeration values of other registers that stop being allowed;
//   - a rename: the pointers of other registers that hold the old handle (Impact of the term);
//   - an approval: the pointers of other registers that reach the term once it is visible.
//
// A rename or an approval always reports what was not checked; any other write only when it warns.
func NewDependentCheck(root string) DependentCheck {
	var host *Set
	var failed error
	return func(p *Plan) []ImpactFinding {
		fx := p.effects()
		if !fx.any() {
			return nil
		}
		if host == nil && failed == nil {
			host, failed = OpenHost(root)
		}
		if failed != nil {
			return []ImpactFinding{{Message: "dependent registers not checked: " + failed.Error()}}
		}
		return host.dependents(root, p, fx)
	}
}

// edit is an entry of the own register a plan changes: as it stands and as it will stand.
type edit struct{ old, new *Record }

// effects is what a plan does that another register can see.
type effects struct {
	reach    bool   // an entry joins, leaves or moves in the hierarchy, or a status, membership or reach changes
	renamed  []edit // the handle changes
	approved []edit // the status becomes approved
}

func (fx effects) any() bool { return fx.reach || len(fx.renamed) > 0 || len(fx.approved) > 0 }

// live is the entry of this ID and kind that is no tombstone, nil when there is none.
func (r *Register) live(id string, kind Kind) *Record {
	for _, rec := range r.ByID(id) {
		if rec.Kind == kind {
			return rec
		}
	}
	return nil
}

func (p *Plan) effects() (fx effects) {
	for _, c := range p.Changes {
		if c.Entry == nil { // a removal
			fx.reach = true
			continue
		}
		old, n := p.reg.live(c.ID, c.Entry.Kind), c.Entry
		if old == nil { // a new entry reaches others only through its parents
			fx.reach = fx.reach || len(n.Parents) > 0
			continue
		}
		if p.reg.HandleOf(old) != p.reg.HandleOf(n) {
			fx.renamed = append(fx.renamed, edit{old, n})
		}
		if old.Status != n.Status && n.Status == "approved" {
			fx.approved = append(fx.approved, edit{old, n})
		}
		fx.reach = fx.reach || old.Status != n.Status || !slices.Equal(old.Parents, n.Parents) ||
			!slices.Equal(old.Members, n.Members) || old.Target != n.Target || old.Reach != n.Reach
	}
	return fx
}

// afterPlan is the host with the own register as the plan leaves it. Everything else is shared.
func (s *Set) afterPlan(p *Plan) (*Set, error) {
	reg, err := Read(p.Scope, []byte(p.Text()))
	if err != nil {
		return nil, err
	}
	own := *s.Own
	own.Records, own.Data = reg.Records, reg.Data
	return &Set{Own: &own, Others: s.Others, Notes: s.Notes, Published: s.Published, skips: s.skips}, nil
}

// dependents reports what the plan does to the other registers of the host, and what it did not
// look at.
func (s *Set) dependents(root string, p *Plan, fx effects) []ImpactFinding {
	var out []ImpactFinding
	seen := map[string]bool{}
	warn := func(format string, a ...any) {
		if msg := fmt.Sprintf(format, a...); !seen[msg] {
			seen[msg] = true
			out = append(out, ImpactFinding{Message: msg})
		}
	}
	after, err := s.afterPlan(p)
	if err != nil {
		return []ImpactFinding{{Message: "dependent registers not checked: " + err.Error()}}
	}
	if fx.reach {
		for _, b := range s.Others {
			before, now := s.reachOf(b), after.reachOf(b)
			for _, k := range sortedPairs(before, now) {
				warn("dependent register %s: %s no longer reaches %s", b.Scope, k[0], k[1])
			}
			for _, k := range sortedPairs(now, before) {
				warn("dependent register %s: %s now reaches %s", b.Scope, k[0], k[1])
			}
			for _, w := range s.enumsBroken(after, b) {
				warn("dependent register %s: %s", b.Scope, w)
			}
		}
	}
	for _, e := range fx.renamed {
		old := e.old
		uses, err := s.foreignUses(root, s.Own.live(old.ID, old.Kind), s.Own)
		if err != nil {
			warn("dependent registers not checked for %s: %s", p.reg.HandleOf(old), err)
		}
		for _, u := range uses {
			warn("dependent register %s: %s (%s, field %s) holds %s#%s, which the rename makes stale",
				u.Register, u.Entry, u.Kind, u.Field, p.reg.HandleOf(old), old.ID)
		}
	}
	for _, e := range fx.approved {
		uses, err := after.foreignUses(root, after.Own.live(e.new.ID, e.new.Kind), after.Own)
		if err != nil {
			warn("dependent registers not checked for %s: %s", p.reg.HandleOf(e.new), err)
		}
		for _, u := range uses {
			warn("dependent register %s: %s (%s, field %s) reaches %s#%s once it is approved",
				u.Register, u.Entry, u.Kind, u.Field, p.reg.HandleOf(e.new), e.new.ID)
		}
	}
	if len(out) > 0 || len(fx.renamed) > 0 || len(fx.approved) > 0 {
		unchecked := (&impactor{set: s, root: root}).notChecked(nil)
		out = append(out, ImpactFinding{Message: "dependent registers not checked: " + strings.Join(unchecked, "; ")})
	}
	return out
}

// foreignUses are the pointers of other registers that hold the entry (Impact without the
// collections that merely show it, which reachOf reports, and the blocks of this root).
func (s *Set) foreignUses(root string, rec *Record, reg *Register) ([]Use, error) {
	rep, err := s.Impact(root, Hit{Record: rec, Register: reg, Handle: reg.HandleOf(rec), Scope: reg.Scope})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rep.Uses, func(u Use) bool {
		return u.Register == reg.Scope || u.Kind == UseInherited || u.Kind == UseBlock
	}), nil
}

// reachOf is what the collections, collection references and term references of register b reach as b
// sees the host: pairs of the referring entry and the entry it reaches.
func (s *Set) reachOf(b *Register) map[[2]string]bool {
	v := s.viewOf(b)
	out := map[[2]string]bool{}
	for i := range b.Records {
		rec := &b.Records[i]
		switch rec.Kind {
		case KindCollection, KindColRef:
			label := "collection " + recName(rec)
			if rec.Kind == KindColRef {
				label = "collection reference " + recName(rec)
			}
			terms, _ := v.shownTerms(v.Resolve(rec))
			for _, t := range terms {
				out[[2]string{label, recName(t.rec)}] = true
			}
		case KindTermRef:
			if origin, oreg, _ := v.termOrigin(rec); origin != nil {
				for _, h := range v.brought(origin, oreg, rec.Reach) {
					out[[2]string{"term reference " + recName(rec), h}] = true
				}
			}
		}
	}
	return out
}

// sortedPairs are the keys of a that b lacks, in order.
func sortedPairs(a, b map[[2]string]bool) [][2]string {
	var out [][2]string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(x, y [2]string) int { return strings.Compare(x[0]+"\x00"+x[1], y[0]+"\x00"+y[1]) })
	return out
}

// enumsBroken are the enumeration values of register b that the host allows now and the plan's
// state of the own register does not.
func (s *Set) enumsBroken(after *Set, b *Register) []string {
	v, av := s.viewOf(b), after.viewOf(b)
	type spaces struct{ before, after enumSpace }
	cache := map[string]spaces{}
	var out []string
	for i := range b.Records {
		rec := &b.Records[i]
		for _, f := range b.schema().Kinds[rec.Kind] {
			value, _ := rec.Extra[f.Name].(string)
			if !f.Ext || f.Type != "enum" || value == "" {
				continue
			}
			key := string(rec.Kind) + "." + f.Name
			sp, ok := cache[key]
			if !ok {
				sp = spaces{v.enumSpace(f), av.enumSpace(f)}
				cache[key] = sp
			}
			if sp.before.missing != "" || sp.after.missing != "" || v.enumProblem(f, sp.before, value) != "" {
				continue
			}
			if why := av.enumProblem(f, sp.after, value); why != "" {
				out = append(out, fmt.Sprintf("%s: field %s: %s", recName(rec), f.Name, why))
			}
		}
	}
	return out
}
