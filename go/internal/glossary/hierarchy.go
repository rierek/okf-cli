package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// termNode is a term of one register of the set: the unit of the hierarchy across registers.
type termNode struct {
	reg *Register
	rec *Record
}

func (n termNode) label() string { return n.reg.HandleOf(n.rec) + "#" + n.rec.ID }

// parentNodes are the terms directly above a term, over every register of the set: a parent entry
// that is a term reference counts as the term it finally names, in whatever register that lies
// (the own one included). unchecked collects the scopes the walk could not enter because the set
// does not hold them.
func (s *Set) parentNodes(n termNode, unchecked map[string]bool) []termNode {
	var out []termNode
	for _, id := range n.rec.Parents {
		for _, e := range n.reg.ByID(id) {
			switch e.Kind {
			case KindTerm:
				out = append(out, termNode{n.reg, e})
			case KindTermRef:
				origin, reg, gone := s.termOriginIn(e, true)
				if gone != "" {
					unchecked[gone] = true
				}
				if origin != nil {
					out = append(out, termNode{reg, origin})
				}
			}
		}
	}
	return out
}

// entryNode is the term an own entry stands for: the term itself, or the origin of a term
// reference; false when a reference leads nowhere.
func (s *Set) entryNode(e *Record, unchecked map[string]bool) (termNode, bool) {
	if e.Kind == KindTerm {
		return termNode{s.Own, e}, true
	}
	origin, reg, gone := s.termOriginIn(e, true)
	if gone != "" {
		unchecked[gone] = true
	}
	return termNode{reg, origin}, origin != nil
}

// hasAncestor reports whether the own term with the ID self lies above the own entry m, through the
// parent links of every register of the set (R42). A cycle that exists already does not loop.
func (s *Set) hasAncestor(m *Record, self string, unchecked map[string]bool) bool {
	start, ok := s.entryNode(m, unchecked)
	if !ok {
		return false
	}
	seen := map[*Record]bool{}
	for todo := []termNode{start}; len(todo) > 0; {
		cur := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[cur.rec] {
			continue
		}
		seen[cur.rec] = true
		for _, parent := range s.parentNodes(cur, unchecked) {
			if parent.reg == s.Own && parent.rec.ID == self {
				return true
			}
			todo = append(todo, parent)
		}
	}
	return false
}

// descends is the cycle test of a new parent m for the own term with the ID self: it looks through
// every register the plan sees, and the plan warns of each register it could not check.
func (p *Plan) descends(m *Record, self string) bool {
	if p.set == nil {
		return p.reg.hasAncestor(m.ID, self)
	}
	unchecked := map[string]bool{}
	found := p.set.hasAncestor(m, self, unchecked)
	for _, scope := range uncheckedScopes(unchecked) {
		msg := uncheckedNote(scope)
		if !slices.ContainsFunc(p.Findings, func(f ImpactFinding) bool { return f.Message == msg }) {
			p.Findings = append(p.Findings, ImpactFinding{Message: msg})
		}
	}
	return found
}

func uncheckedScopes(unchecked map[string]bool) []string {
	scopes := make([]string, 0, len(unchecked))
	for scope := range unchecked {
		scopes = append(scopes, scope)
	}
	slices.Sort(scopes)
	return scopes
}

func uncheckedNote(scope string) string {
	return fmt.Sprintf("hierarchy: register '%s' not checked: the host does not give it", scope)
}

// pickOwn finds an entry of the own register for a role; a plan of a Set also accepts the term of
// another register that the own register references directly (see Set.pickOwn).
func (p *Plan) pickOwn(role, q string, of []Kind) (*Record, string) {
	if p.set == nil {
		return p.reg.pick(role, q, of)
	}
	return p.set.pickOwn(role, q, of)
}

// hierarchyCycles lists the cycles of parent links that run through more than one register of the
// set, each once, as the terms along it, and the scopes the walk could not enter. A cycle inside
// one register is `validate data`'s own check.
func (s *Set) hierarchyCycles() (cycles [][]termNode, unchecked []string) {
	missing := map[string]bool{}
	const (
		onPath = 1
		done   = 2
	)
	state := map[*Record]int{}
	reported := map[string]bool{}
	var path []termNode
	var walk func(n termNode)
	walk = func(n termNode) {
		state[n.rec] = onPath
		path = append(path, n)
		for _, parent := range s.parentNodes(n, missing) {
			switch state[parent.rec] {
			case 0:
				walk(parent)
			case onPath:
				loop := slices.Clone(path[slices.IndexFunc(path, func(x termNode) bool { return x.rec == parent.rec }):])
				scopes := map[string]bool{}
				keys := make([]string, len(loop))
				for i, x := range loop {
					scopes[x.reg.Scope] = true
					keys[i] = x.reg.Scope + "#" + x.rec.ID
				}
				slices.Sort(keys)
				if key := strings.Join(keys, " "); len(scopes) > 1 && !reported[key] {
					reported[key] = true
					cycles = append(cycles, loop)
				}
			}
		}
		path = path[:len(path)-1]
		state[n.rec] = done
	}
	for _, reg := range append([]*Register{s.Own}, s.Others...) {
		for i := range reg.Records {
			if rec := &reg.Records[i]; rec.Kind == KindTerm && state[rec] == 0 {
				walk(termNode{reg, rec})
			}
		}
	}
	return cycles, uncheckedScopes(missing)
}
