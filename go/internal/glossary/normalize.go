package glossary

import (
	"fmt"
	"slices"
	"strings"
)

// The shared normalising step of the write verbs: add and set read the name, alias,
// avoid entries, references, parents, description and summary of a term through these methods, so
// that one rule decides what is stored and what is refused. Text is trimmed; a name, alias or
// avoid entry needs a letter or digit; a refusal quotes the input as the caller gave it.

const noSlug = "required, with at least one letter or digit"

func (p *Plan) normName(s string) string {
	name := strings.TrimSpace(s)
	if Slug(name) == "" {
		p.refuse("name: "+noSlug, "")
	}
	return name
}

func (p *Plan) normSummary(s string) string {
	summary := strings.TrimSpace(s)
	if summary == "" {
		p.refuse("summary: required", "")
	}
	return summary
}

func normDescription(s string) string { return strings.TrimSpace(s) }

func (p *Plan) normAliases(in []string) []Alias {
	var out []Alias
	for _, text := range in {
		a := ParseAlias(text)
		if Slug(a.Name) == "" {
			p.refuse(fmt.Sprintf("alias %q: %s", text, noSlug), "")
		}
		out = append(out, a)
	}
	return out
}

func (p *Plan) normAvoid(in []string) []string {
	var out []string
	for _, text := range in {
		word := strings.TrimSpace(text)
		if Slug(word) == "" {
			p.refuse(fmt.Sprintf("avoid entry %q: %s", text, noSlug), "")
		}
		out = append(out, word)
	}
	return out
}

func (p *Plan) normReferences(in []string) []Reference {
	var out []Reference
	for _, text := range in {
		if ref, problem := p.reg.ParseReference(text); problem != "" {
			p.refuse(problem, "")
		} else {
			out = append(out, ref)
		}
	}
	return out
}

// normParents finds the parents of a term that has the ID self (empty for a term not yet added) and
// the status it will have: each query names one term of the register (or, for a plan of a Set, a
// foreign term it references directly), none that makes a cycle.
func (p *Plan) normParents(in []string, status, self string) []string {
	var out []string
	for _, q := range in {
		m, problem := p.pickOwn("parent", q, []Kind{KindTerm, KindTermRef})
		switch {
		case problem != "":
			p.refuse(problem, "")
		case status == StatusApproved && m.Kind == KindTerm && m.Status != StatusApproved:
			p.refuse(fmt.Sprintf("parent %q: %s is draft; an approved term needs an approved parent", q, p.reg.HandleOf(m)), "")
		case self != "" && m.ID == self:
			p.refuse(fmt.Sprintf("parent %q: a term is not its own parent", q), "")
		case self != "" && p.descends(m, self):
			p.refuse(fmt.Sprintf("parent %q: it descends from this term, the parents would form a cycle", q), "")
		case !slices.Contains(out, m.ID):
			out = append(out, m.ID)
		}
	}
	return out
}

// hasAncestor reports whether the term anc is above the record id, through the parents of the
// own register. A cycle already in the data does not loop.
func (r *Register) hasAncestor(id, anc string) bool {
	seen := map[string]bool{}
	for todo := []string{id}; len(todo) > 0; {
		cur := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		for _, rec := range r.ByID(cur) {
			for _, parent := range rec.Parents {
				if parent == anc {
					return true
				}
				todo = append(todo, parent)
			}
		}
	}
	return false
}

// warnSummary adds a warning to the plan when the summary of rec is longer than the schema allows
// (D76); the write goes on.
func (p *Plan) warnSummary(rec *Record) {
	f, _ := p.reg.schema().Field(KindTerm, "summary")
	if n := sentences(rec.Summary); f.MaxSentences > 0 && n > f.MaxSentences {
		handle := p.reg.HandleOf(rec)
		p.Findings = append(p.Findings, ImpactFinding{
			Message: fmt.Sprintf("%s: summary has %d sentences, more than %d", handle, n, f.MaxSentences), Handle: handle})
	}
}

// schema is the schema of the register: the core alone when it was read without a root.
func (r *Register) schema() *Schema {
	if r.Schema == nil {
		return CoreSchema()
	}
	return r.Schema
}
