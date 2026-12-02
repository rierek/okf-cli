// The tree of the glossary view: the own project as the only root; below it the own collections,
// the collection references and the node "Hierarchy (all terms)". The tree is drawn from the
// register through the core: membership and counting come from Set.Resolve and Set.ShownTerms,
// visibility from Set.Origin, the origin of a term reference from Set.TermOrigin. The tree only
// arranges what the core says, by the parent links of the entries.

package tui

import (
	"maps"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
)

// nodeKind is what a tree node stands for.
type nodeKind int

const (
	nodeRoot nodeKind = iota
	nodeCollection
	nodeColRef
	nodeHierarchy
	nodeTerm // a term of any register; ref and origin tell which
	nodeNote // a line without an entry, e.g. a register the host lacks
)

// showFilter is the choice of the filter "Show": which terms the tree lists.
type showFilter int

const (
	showAll showFilter = iota
	showOwn
	showReferenced
	showFilterCount
)

var showLabels = [showFilterCount]string{"All", "Own only", "Referenced only"}

// gFilter is the filter of the glossary view. allRegisters is the search filter that reaches the
// terms of the included registers that the own register does not reference.
type gFilter struct {
	show         showFilter
	allRegisters bool
	query        string
}

// gnode is one node of the tree. A term node holds the term and its register; ref is the own term
// reference that brings a foreign term to this place (nil for an own term or a term that only a
// subtree reach brings), origin the origin of a foreign term, inherited whether a collection holds
// the term through a parent and not as a member.
type gnode struct {
	key       string
	kind      nodeKind
	label     string
	rec       *glossary.Record
	reg       *glossary.Register
	ref       *glossary.Record
	origin    string
	inherited bool
	count     int // terms a collection shows
	children  []*gnode
}

// termKey names a term of a register; two registers may use one ID.
type termKey struct{ scope, id string }

func tkey(reg *glossary.Register, rec *glossary.Record) termKey { return termKey{reg.Scope, rec.ID} }

// treeBuilder holds the set and the filter one tree is built from.
type treeBuilder struct {
	set   *glossary.Set
	f     gFilter
	refOf map[termKey]*glossary.Record // own term reference that points at a term, by its origin
}

// buildTree builds the tree of the set: the root node with everything below it.
func buildTree(set *glossary.Set, f gFilter) *gnode {
	b := &treeBuilder{set: set, f: f, refOf: map[termKey]*glossary.Record{}}
	own := set.Own
	for i := range own.Records {
		ref := &own.Records[i]
		if ref.Kind != glossary.KindTermRef {
			continue
		}
		if origin, reg, _ := set.TermOrigin(ref); origin != nil {
			if _, taken := b.refOf[tkey(reg, origin)]; !taken {
				b.refOf[tkey(reg, origin)] = ref
			}
		}
	}
	root := &gnode{key: "root", kind: nodeRoot, label: own.Scope}
	if !own.Declared {
		root.label = "(no register)"
	}
	var cols, colrefs []*glossary.Record
	for i := range own.Records {
		switch rec := &own.Records[i]; rec.Kind {
		case glossary.KindCollection:
			cols = append(cols, rec)
		case glossary.KindColRef:
			colrefs = append(colrefs, rec)
		}
	}
	for _, rec := range byName(cols) {
		root.children = append(root.children, b.collection(rec, "root", nil))
	}
	for _, rec := range byName(colrefs) {
		root.children = append(root.children, b.colRef(rec, "root"))
	}
	root.children = append(root.children, b.hierarchy())
	return root
}

// byName sorts records by lowercase name, equal names by ID.
func byName(recs []*glossary.Record) []*glossary.Record {
	slices.SortStableFunc(recs, func(a, b *glossary.Record) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return recs
}

// collection builds the node of an own collection: its nested collections and collection
// references, then the terms it holds, members first and their descendants below them. The terms
// are the ones Set.Resolve and Set.ShownTerms give for the term members of the collection. path
// holds the collections above, so a nesting cycle that was written by hand ends.
func (b *treeBuilder) collection(col *glossary.Record, parentKey string, path []*glossary.Record) *gnode {
	n := &gnode{key: parentKey + "/col:" + col.ID, kind: nodeCollection, rec: col, reg: b.set.Own}
	n.label = col.Name
	shownAll, _ := b.set.ShownTerms(b.set.Resolve(col)) // nested collections resolved
	n.count = len(shownAll)
	path = append(path, col)
	var ids []string
	direct := map[termKey]bool{}
	for _, id := range col.Members {
		for _, m := range b.set.Own.ByID(id) {
			switch m.Kind {
			case glossary.KindCollection:
				if !slices.Contains(path, m) {
					n.children = append(n.children, b.collection(m, n.key, path))
				}
			case glossary.KindColRef:
				n.children = append(n.children, b.colRef(m, n.key))
			case glossary.KindTerm, glossary.KindTermRef:
				ids = append(ids, m.ID)
				if m.Kind == glossary.KindTerm {
					direct[tkey(b.set.Own, m)] = true
				} else if origin, reg, _ := b.set.TermOrigin(m); origin != nil {
					direct[tkey(reg, origin)] = true
				}
			}
		}
	}
	shown, missing := b.set.ShownTerms(b.set.Resolve(&glossary.Record{Kind: glossary.KindCollection, Members: ids}))
	n.children = append(n.children, b.forest(b.keep(shown), n.key, direct)...)
	for _, scope := range missing {
		n.children = append(n.children, &gnode{key: n.key + "/missing:" + scope, kind: nodeNote, label: "(register " + scope + " is not available)"})
	}
	return n
}

// colRef builds the node of a collection reference: the terms its origin collection brings, as
// Set.Resolve and Set.ShownTerms give them (nested collections and chains of references resolved,
// no foreign draft), with the own children of those terms below them. They stand as the origin
// project's terms, none of them as a member of the own register.
func (b *treeBuilder) colRef(ref *glossary.Record, parentKey string) *gnode {
	n := &gnode{key: parentKey + "/colref:" + ref.ID, kind: nodeColRef, label: ref.Name, rec: ref, reg: b.set.Own}
	shown, missing := b.set.ShownTerms(b.set.Resolve(ref))
	n.count = len(shown)
	n.children = b.forest(b.keep(shown), n.key, nil)
	b.viaReference(n)
	for _, scope := range missing {
		n.children = append(n.children, &gnode{key: n.key + "/missing:" + scope, kind: nodeNote, label: "(register " + scope + " is not available)"})
	}
	return n
}

// viaReference marks the terms below a collection reference as referenced: the own register points
// at them through it, where Set.Origin, which looks at the term references, calls them available.
func (b *treeBuilder) viaReference(n *gnode) {
	for _, c := range n.children {
		if c.origin == glossary.OriginAvailable {
			c.origin = glossary.OriginReferenced
		}
		b.viaReference(c)
	}
}

// hierarchy builds the node "Hierarchy (all terms)": every own term and every term reference of
// the own register by its parents, plus, with the search filter "all registers", the terms of the
// included registers that stand outside the own register's references.
func (b *treeBuilder) hierarchy() *gnode {
	n := &gnode{key: "root/hierarchy", kind: nodeHierarchy, label: "Hierarchy (all terms)"}
	var ids []string
	for i := range b.set.Own.Records {
		if rec := &b.set.Own.Records[i]; rec.Kind == glossary.KindTerm || rec.Kind == glossary.KindTermRef {
			ids = append(ids, rec.ID)
		}
	}
	shown, _ := b.set.ShownTerms(b.set.Resolve(&glossary.Record{Kind: glossary.KindCollection, Members: ids}))
	direct := map[termKey]bool{}
	for _, t := range shown {
		direct[tkey(t.Register, t.Record)] = true
	}
	n.children = b.forest(b.keep(shown), n.key, direct)
	if b.f.allRegisters && b.f.show == showAll {
		held := maps.Clone(direct)
		for i := range b.set.Own.Records { // what a collection reference brings is referenced
			if ref := &b.set.Own.Records[i]; ref.Kind == glossary.KindColRef {
				brought, _ := b.set.ShownTerms(b.set.Resolve(ref))
				for _, t := range brought {
					held[tkey(t.Register, t.Record)] = true
				}
			}
		}
		n.children = append(n.children, b.available(n.key, held)...)
	}
	return n
}

// available lists the terms of the included registers that the own register does not reference,
// in view as available (never a foreign draft).
func (b *treeBuilder) available(parentKey string, held map[termKey]bool) []*gnode {
	var out []glossary.ShownTerm
	for _, reg := range b.set.Others {
		for i := range reg.Records {
			rec := &reg.Records[i]
			if rec.Kind != glossary.KindTerm || held[tkey(reg, rec)] {
				continue
			}
			if origin, ok := b.set.Origin(rec, true); ok && origin == glossary.OriginAvailable {
				out = append(out, glossary.ShownTerm{Record: rec, Register: reg})
			}
		}
	}
	return b.forest(b.keepQuery(out), parentKey, nil)
}

// keep applies the filter to the terms a node shows: the choice All, Own only or Referenced only,
// then the query.
func (b *treeBuilder) keep(terms []glossary.ShownTerm) []glossary.ShownTerm {
	switch b.f.show {
	case showOwn:
		terms = slices.DeleteFunc(slices.Clone(terms), func(t glossary.ShownTerm) bool { return t.Register != b.set.Own })
	case showReferenced:
		terms = slices.DeleteFunc(slices.Clone(terms), func(t glossary.ShownTerm) bool { return t.Register == b.set.Own })
	}
	return b.keepQuery(terms)
}

// keepQuery keeps the terms whose name, alias or summary holds the query, ignoring case.
func (b *treeBuilder) keepQuery(terms []glossary.ShownTerm) []glossary.ShownTerm {
	q := strings.ToLower(strings.TrimSpace(b.f.query))
	if q == "" {
		return terms
	}
	return slices.DeleteFunc(slices.Clone(terms), func(t glossary.ShownTerm) bool {
		hay := []string{t.Record.Name, t.Record.Summary}
		for _, a := range t.Record.Aliases {
			hay = append(hay, a.Name)
		}
		return !strings.Contains(strings.ToLower(strings.Join(hay, "\n")), q)
	})
}

// forest arranges terms by their parent links into trees: a term stands below each parent that is
// among the terms, the others are roots. direct names the terms that are members (the rest is
// inherited). A parent cycle that was written by hand leaves terms without a root; they stand as
// roots too. Siblings are in name order.
func (b *treeBuilder) forest(terms []glossary.ShownTerm, parentKey string, direct map[termKey]bool) []*gnode {
	slices.SortStableFunc(terms, func(a, c glossary.ShownTerm) int {
		if d := strings.Compare(strings.ToLower(a.Record.Name), strings.ToLower(c.Record.Name)); d != 0 {
			return d
		}
		return strings.Compare(a.Register.Scope+a.Record.ID, c.Register.Scope+c.Record.ID)
	})
	in := map[termKey]glossary.ShownTerm{}
	for _, t := range terms {
		in[tkey(t.Register, t.Record)] = t
	}
	kids := map[termKey][]glossary.ShownTerm{}
	hasParent := map[termKey]bool{}
	for _, t := range terms {
		for _, p := range b.parents(t, in) {
			kids[p] = append(kids[p], t)
			hasParent[tkey(t.Register, t.Record)] = true
		}
	}
	seen := map[termKey]bool{}
	var build func(t glossary.ShownTerm, key string, path []termKey) *gnode
	build = func(t glossary.ShownTerm, key string, path []termKey) *gnode {
		tk := tkey(t.Register, t.Record)
		seen[tk] = true
		n := b.termNode(t, key, direct != nil && !direct[tk])
		path = append(path, tk)
		for _, c := range kids[tk] {
			if !slices.Contains(path, tkey(c.Register, c.Record)) {
				n.children = append(n.children, build(c, n.key, path))
			}
		}
		return n
	}
	var out []*gnode
	for _, t := range terms {
		if !hasParent[tkey(t.Register, t.Record)] {
			out = append(out, build(t, parentKey, nil))
		}
	}
	for _, t := range terms { // what a parent cycle left out
		if !seen[tkey(t.Register, t.Record)] {
			out = append(out, build(t, parentKey, nil))
		}
	}
	return out
}

// parents are the terms among in that the term stands below: its parents in its own register, a
// parent that is a term reference counting as the term it points at.
func (b *treeBuilder) parents(t glossary.ShownTerm, in map[termKey]glossary.ShownTerm) []termKey {
	var out []termKey
	for _, id := range t.Record.Parents {
		for _, p := range t.Register.ByID(id) {
			target, reg := p, t.Register
			if p.Kind == glossary.KindTermRef {
				var gone string
				if target, reg, gone = b.set.TermOrigin(p); target == nil || gone != "" {
					continue
				}
			}
			if k := tkey(reg, target); target.Kind == glossary.KindTerm && !slices.Contains(out, k) {
				if _, ok := in[k]; ok {
					out = append(out, k)
				}
			}
		}
	}
	return out
}

// termNode is the node of one term.
func (b *treeBuilder) termNode(t glossary.ShownTerm, parentKey string, inherited bool) *gnode {
	n := &gnode{
		key: parentKey + "/trm:" + t.Register.Scope + ":" + t.Record.ID, kind: nodeTerm, label: t.Record.Name,
		rec: t.Record, reg: t.Register, inherited: inherited,
	}
	if t.Register != b.set.Own {
		n.ref = b.refOf[tkey(t.Register, t.Record)]
		n.origin, _ = b.set.Origin(t.Record, true)
	}
	return n
}
