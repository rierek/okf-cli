package glossary

import (
	"cmp"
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

func compareNodes(a, b termNode) int {
	return cmp.Or(strings.Compare(a.reg.Scope, b.reg.Scope), strings.Compare(a.rec.ID, b.rec.ID))
}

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
				origin, reg, gone := s.termOrigin(e)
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
	origin, reg, gone := s.termOrigin(e)
	if gone != "" {
		unchecked[gone] = true
	}
	return termNode{reg, origin}, origin != nil
}

// hasAncestor reports whether the own term with the ID self is the own entry m or lies above it,
// through the parent links of every register of the set (R42). A cycle that exists already does
// not loop.
func (s *Set) hasAncestor(m *Record, self string, unchecked map[string]bool) bool {
	start, ok := s.entryNode(m, unchecked)
	if !ok {
		return false
	}
	seen := map[*Record]bool{}
	for todo := []termNode{start}; len(todo) > 0; {
		cur := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if cur.reg == s.Own && cur.rec.ID == self {
			return true
		}
		if seen[cur.rec] {
			continue
		}
		seen[cur.rec] = true
		todo = append(todo, s.parentNodes(cur, unchecked)...)
	}
	return false
}

// descends is the cycle test of a new parent m for the own term with the ID self: it looks through
// every register the plan sees, and the plan warns of each register it could not check.
func (p *Plan) descends(m *Record, self string) bool {
	unchecked := map[string]bool{}
	found := p.set.hasAncestor(m, self, unchecked)
	for _, scope := range uncheckedScopes(unchecked) {
		msg := uncheckedNote(scope)
		if !slices.ContainsFunc(p.Findings, func(f ImpactFinding) bool { return f.Message == msg }) {
			p.Findings = append(p.Findings, ImpactFinding{Message: msg, Kind: FindingNotChecked})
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

// hierarchyCycles lists every group of terms that hold each other up through parent links and
// span more than one register of the set (the strongly connected components of the parent graph,
// Tarjan), and the scopes the walk could not enter. A group holds its terms sorted by scope and
// ID, the groups are sorted by their first term. A cycle inside one register is the own
// register's check in `validate data`.
func (s *Set) hierarchyCycles() (groups [][]termNode, unchecked []string) {
	missing := map[string]bool{}
	index := map[*Record]int{}
	low := map[*Record]int{}
	onStack := map[*Record]bool{}
	var stack []termNode
	var connect func(v termNode)
	connect = func(v termNode) {
		index[v.rec], low[v.rec] = len(index), len(index)
		stack = append(stack, v)
		onStack[v.rec] = true
		for _, w := range s.parentNodes(v, missing) {
			if _, seen := index[w.rec]; !seen {
				connect(w)
				low[v.rec] = min(low[v.rec], low[w.rec])
			} else if onStack[w.rec] {
				low[v.rec] = min(low[v.rec], index[w.rec])
			}
		}
		if low[v.rec] != index[v.rec] {
			return
		}
		var group []termNode
		for {
			w := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[w.rec] = false
			group = append(group, w)
			if w.rec == v.rec {
				break
			}
		}
		scopes := map[string]bool{}
		for _, n := range group {
			scopes[n.reg.Scope] = true
		}
		if len(scopes) > 1 {
			slices.SortFunc(group, compareNodes)
			groups = append(groups, group)
		}
	}
	for _, reg := range append([]*Register{s.Own}, s.Others...) {
		for i := range reg.Records {
			if rec := &reg.Records[i]; rec.Kind == KindTerm {
				if _, seen := index[rec]; !seen {
					connect(termNode{reg, rec})
				}
			}
		}
	}
	slices.SortFunc(groups, func(a, b []termNode) int { return compareNodes(a[0], b[0]) })
	return groups, uncheckedScopes(missing)
}

// cyclePath is the shortest cycle through the first term of a group, as the terms along the parent
// links with the first term at both ends.
func (s *Set) cyclePath(group []termNode) []termNode {
	in := map[*Record]bool{}
	for _, n := range group {
		in[n.rec] = true
	}
	from := map[*Record]termNode{} // the node a term was reached from
	var queue []termNode
	for queue = []termNode{group[0]}; len(queue) > 0; queue = queue[1:] {
		for _, w := range s.parentNodes(queue[0], map[string]bool{}) {
			if !in[w.rec] {
				continue
			}
			if w.rec == group[0].rec {
				path := []termNode{group[0]}
				for cur := queue[0]; cur.rec != group[0].rec; cur = from[cur.rec] {
					path = append(path, cur)
				}
				slices.Reverse(path[1:])
				return append(path, group[0])
			}
			if _, seen := from[w.rec]; !seen {
				from[w.rec] = queue[0]
				queue = append(queue, w)
			}
		}
	}
	return group
}
