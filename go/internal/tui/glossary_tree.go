// The tree of the glossary view: the own project as the only root; below it the own collections,
// the collection references and the node "Hierarchy (all terms)". The tree is drawn from the
// register through the core: membership and counting come from Set.Resolve and Set.ShownTerms,
// visibility from Set.Origin, the origin of a term reference from Set.TermOrigin. The tree only
// arranges what the core says, by the parent links of the entries.

package tui

import (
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

var showLabels = [showFilterCount]string{"All", "Own only", "Referenced"}

// gFilter is the filter of the glossary view. allRegisters is the search filter that reaches the
// terms of the included registers that the own register does not reference.
type gFilter struct {
	show         showFilter
	allRegisters bool
	query        string
}

// gnode is one node of the tree. A term node holds the term and its register; ref is the own term
// reference that brings a foreign term to this place, the first one of refs (nil for an own term or
// a term that only a subtree reach brings), origin the origin of a foreign term, inherited whether a collection holds
// the term through a parent and not as a member.
type gnode struct {
	key       string
	kind      nodeKind
	label     string
	rec       *glossary.Record
	reg       *glossary.Register
	ref       *glossary.Record   // the first own term reference to the term
	refs      []*glossary.Record // every own term reference to it, in ID order
	origin    string
	via       string // the collection reference a term stands under, "" for none
	inherited bool
	count     int // terms a collection shows
	children  []*gnode
}

// termKey names a term of a register; two registers may use one ID.
type termKey struct{ scope, id string }

func tkey(reg *glossary.Register, rec *glossary.Record) termKey { return termKey{reg.Scope, rec.ID} }

// gtree is a built tree with what the detail pane reads beside it: the own collections and
// collection references that hold each term, in ID order, counted once here as Set.CollectionsOf
// counts them, so drawing a frame runs no resolution.
type gtree struct {
	root  *gnode
	holds map[termKey][]*glossary.Record
}

// treeBuilder holds the set and the filter one tree is built from.
type treeBuilder struct {
	set   *glossary.Set
	f     gFilter
	refs  map[termKey][]*glossary.Record // own term references that point at a term, by its origin, in ID order
	shown map[*glossary.Record]shownSet
	// termsOnly are the shown terms of the term members of a collection that has nested ones
	termsOnly map[*glossary.Record]shownSet
	hits      map[termKey]bool // the entries Set.Lookup finds for the query
}

// shownOf are the terms a collection or collection reference of the own register shows, resolved
// once per entry.
func (b *treeBuilder) shownOf(col *glossary.Record) shownSet {
	if s, ok := b.shown[col]; ok {
		return s
	}
	var s shownSet
	s.terms, s.missing = b.set.ShownTerms(b.set.Resolve(col))
	b.shown[col] = s
	return s
}

// termMembersOf are the terms the term members of a nested collection show, resolved once per
// collection (it stands at several places when nested in several).
func (b *treeBuilder) termMembersOf(col *glossary.Record, ids []string) shownSet {
	if s, ok := b.termsOnly[col]; ok {
		return s
	}
	var s shownSet
	s.terms, s.missing = b.set.ShownTerms(b.set.Resolve(&glossary.Record{Kind: glossary.KindCollection, Members: ids}))
	b.termsOnly[col] = s
	return s
}

// shownSet is what Set.ShownTerms says of a collection: its terms, and the scopes of the registers
// its references need and the set lacks.
type shownSet struct {
	terms   []glossary.ShownTerm
	missing []string
}

// buildTree builds the tree of the set: the root node with everything below it.
func buildTree(set *glossary.Set, f gFilter) gtree {
	b := &treeBuilder{set: set, f: f, refs: map[termKey][]*glossary.Record{}, shown: map[*glossary.Record]shownSet{}, termsOnly: map[*glossary.Record]shownSet{}}
	own := set.Own
	holds := map[termKey][]*glossary.Record{}
	for i := range own.Records {
		switch rec := &own.Records[i]; rec.Kind {
		case glossary.KindTermRef:
			if origin, reg, _ := set.TermOrigin(rec); origin != nil {
				b.refs[tkey(reg, origin)] = append(b.refs[tkey(reg, origin)], rec)
			}
		case glossary.KindCollection, glossary.KindColRef:
			for _, t := range b.shownOf(rec).terms {
				holds[tkey(t.Register, t.Record)] = append(holds[tkey(t.Register, t.Record)], rec)
			}
		}
	}
	if q := strings.TrimSpace(f.query); q != "" {
		b.hits = map[termKey]bool{}
		for _, h := range set.Lookup(q, f.allRegisters).Hits {
			b.hits[tkey(h.Register, h.Record)] = true
		}
	}
	root := &gnode{key: "root", kind: nodeRoot, label: own.Scope}
	switch {
	case set.Published && !own.Declared:
		root.label = "(published registers)"
	case !own.Declared:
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
	return gtree{root, holds}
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
	n.count = len(b.shownOf(col).terms) // nested collections resolved
	path = append(path, col)
	var ids []string
	nested := false
	direct := map[termKey]bool{}
	for _, id := range col.Members {
		for _, m := range b.set.Own.ByID(id) {
			switch m.Kind {
			case glossary.KindCollection:
				nested = true
				if !slices.Contains(path, m) {
					n.children = append(n.children, b.collection(m, n.key, path))
				}
			case glossary.KindColRef:
				nested = true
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
	own := b.shownOf(col) // a collection without nested ones holds just these terms
	if nested {           // the terms of the term members alone: the nested collections show them themselves
		own = b.termMembersOf(col, ids)
	}
	n.children = append(n.children, b.forest(b.keep(own.terms), n.key, direct)...)
	for _, scope := range own.missing {
		n.children = append(n.children, &gnode{key: n.key + "/missing:" + scope, kind: nodeNote, label: "(register " + scope + " is not available)"})
	}
	return n
}

// colRef builds the node of a collection reference: the terms its origin collection brings, as
// Set.Resolve and Set.ShownTerms give them (nested collections and chains of references resolved,
// no foreign draft), nested by their parents. The terms the origin collection (or one nested in it)
// holds as members stand plain, the others as inherited; the own children of a brought term come
// below it. The origin word of each term is the one Set.Origin gives; the terms say which
// collection reference they stand under.
func (b *treeBuilder) colRef(ref *glossary.Record, parentKey string) *gnode {
	n := &gnode{key: parentKey + "/colref:" + ref.ID, kind: nodeColRef, label: ref.Name, rec: ref, reg: b.set.Own}
	shown := b.shownOf(ref)
	n.count = len(shown.terms)
	n.children = b.forest(b.keep(shown.terms), n.key, b.originMembers(ref))
	markVia(n, ref.Name)
	for _, scope := range shown.missing {
		n.children = append(n.children, &gnode{key: n.key + "/missing:" + scope, kind: nodeNote, label: "(register " + scope + " is not available)"})
	}
	return n
}

// originMembers are the terms that the collection a collection reference finally names holds as
// members, with the collections nested in it and the ones its own references reach.
func (b *treeBuilder) originMembers(ref *glossary.Record) map[termKey]bool {
	members := map[termKey]bool{}
	seen := map[*glossary.Record]bool{}
	var walk func(reg *glossary.Register, c *glossary.Record)
	walk = func(reg *glossary.Register, c *glossary.Record) {
		if seen[c] {
			return
		}
		seen[c] = true
		for _, id := range c.Members {
			for _, m := range reg.ByID(id) {
				switch m.Kind {
				case glossary.KindTerm:
					members[tkey(reg, m)] = true
				case glossary.KindTermRef:
					if t, treg, _ := b.set.TermOrigin(m); t != nil {
						members[tkey(treg, t)] = true
					}
				case glossary.KindCollection:
					walk(reg, m)
				case glossary.KindColRef:
					if t, creg, _ := b.set.CollectionOrigin(m); t != nil {
						walk(creg, t)
					}
				}
			}
		}
	}
	if target, reg, _ := b.set.CollectionOrigin(ref); target != nil {
		walk(reg, target)
	}
	return members
}

// markVia records on the term nodes below n the collection reference they stand under.
func markVia(n *gnode, name string) {
	for _, c := range n.children {
		c.via = name
		markVia(c, name)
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
	if b.set.Published { // a KC root: the published terms are all in view (the set of Set.Index)
		n.children = append(n.children, b.forest(b.keep(b.published()), n.key, nil)...)
	}
	if b.f.allRegisters && b.f.show == showAll {
		n.children = append(n.children, b.available(n.key, direct)...)
	}
	return n
}

// published are the terms of the published registers, as Set.Index lists them.
func (b *treeBuilder) published() []glossary.ShownTerm {
	var out []glossary.ShownTerm
	for _, e := range b.set.Index() {
		if e.Origin == glossary.OriginOwn {
			continue
		}
		if i := slices.IndexFunc(b.set.Others, func(r *glossary.Register) bool { return r.Scope == e.Scope }); i >= 0 {
			out = append(out, glossary.ShownTerm{Record: e.Record, Register: b.set.Others[i]})
		}
	}
	return out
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

// keep applies the filter to the terms a node shows: the choice All, Own only or Referenced,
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

// keepQuery keeps the terms whose name, alias or summary holds the query (entryMatch), and the
// ones Set.Lookup finds for it.
//
// Deliberate deviation from SRC-7 (SHOULD in the TUI spec): the filtered tree shows no context
// rows, neither the ancestors nor the siblings of a match; a match whose parent does not match
// stands at the top level. See D118 and the lif item OKFT-q73e.
func (b *treeBuilder) keepQuery(terms []glossary.ShownTerm) []glossary.ShownTerm {
	q := strings.TrimSpace(b.f.query)
	if q == "" {
		return terms
	}
	return slices.DeleteFunc(slices.Clone(terms), func(t glossary.ShownTerm) bool {
		if b.hits[tkey(t.Register, t.Record)] { // an ID, handle or discouraged name that Set.Lookup finds
			return false
		}
		if entryMatch(q, t.Record.Name) || entryMatch(q, t.Record.Summary) {
			return false
		}
		return !slices.ContainsFunc(t.Record.Aliases, func(a glossary.Alias) bool { return entryMatch(q, a.Name) })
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
		n.refs = b.refs[tkey(t.Register, t.Record)]
		if len(n.refs) > 0 {
			n.ref = n.refs[0]
		}
		n.origin, _ = b.set.Origin(t.Record, true)
	}
	return n
}
