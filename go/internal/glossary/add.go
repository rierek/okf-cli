package glossary

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
)

// Statuses a term can start with (R11).
const (
	StatusDraft    = "draft"
	StatusApproved = "approved"
)

// ReferenceTypes are the core types of a typed reference (R9).
var ReferenceTypes = []string{"documentation", "architecture", "code"}

// langTag is what an alias suffix after `@` must look like to count as a language.
var langTag = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]+)*$`)

// randomStart is where the search for a free ID starts; a variable so tests can fix it.
var randomStart = func() int { return rand.IntN(0x10000) }

// NewTerm is the request of `add`, as the command line gives it: Aliases are `name` or
// `name@lang`, References `type=target`, Parents any query that finds one term of the register.
type NewTerm struct {
	Name            string
	Summary         string
	Description     string
	Status          string // empty means draft
	Aliases         []string
	Avoid           []string
	Parents         []string
	References      []string
	LanguageNeutral bool
}

// PlanAdd plans a new term (R7): status draft unless asked, a generated ID, the handle from the
// name. The plan lists every refusal at once: a missing field, a word that another term already
// holds (compared case-blind and by slug, over names, aliases and `avoid` entries, D101), a word
// the term lists twice, a parent that is none or many, an unknown reference type.
func (r *Register) PlanAdd(in NewTerm, check DependentCheck) *Plan {
	p := r.newPlan("add")
	if len(p.Refusals) > 0 {
		return p
	}
	rec := Record{Kind: KindTerm, Name: strings.TrimSpace(in.Name), Summary: strings.TrimSpace(in.Summary),
		Description: in.Description, Status: in.Status, LanguageNeutral: in.LanguageNeutral}
	if Slug(rec.Name) == "" {
		p.refuse("name: required, with at least one letter or digit", "")
	}
	if rec.Summary == "" {
		p.refuse("summary: required", "")
	}
	switch rec.Status {
	case "":
		rec.Status = StatusDraft
	case StatusDraft, StatusApproved:
	default:
		p.refuse(fmt.Sprintf("status %q: draft or approved", rec.Status), "")
	}
	for _, text := range in.Aliases {
		a := ParseAlias(text)
		if Slug(a.Name) == "" {
			p.refuse(fmt.Sprintf("alias %q: required, with at least one letter or digit", text), "")
		}
		rec.Aliases = append(rec.Aliases, a)
	}
	for _, text := range in.Avoid {
		text = strings.TrimSpace(text)
		if Slug(text) == "" {
			p.refuse(fmt.Sprintf("avoid entry %q: required, with at least one letter or digit", text), "")
		}
		rec.Avoid = append(rec.Avoid, text)
	}
	for _, ref := range in.References {
		if reference, problem := ParseReference(ref); problem != "" {
			p.refuse(problem, "")
		} else {
			rec.References = append(rec.References, reference)
		}
	}
	for _, q := range in.Parents {
		id, problem := r.parent(q, rec.Status)
		switch {
		case problem != "":
			p.refuse(problem, "")
		case !slices.Contains(rec.Parents, id):
			rec.Parents = append(rec.Parents, id)
		}
	}
	p.wordRefusals(&rec)
	id, ok := p.freeID()
	if !ok {
		p.refuse("the register has no free ID left", "")
	}
	if len(p.Refusals) == 0 {
		rec.ID = id
		rec.Handle = r.HandleOf(&rec)
		p.Changes = append(p.Changes, Change{Op: OpAdd, ID: id, Entry: &rec})
	}
	p.check(check)
	return p
}

// ParseAlias reads `name@lang`: the part after the last `@` is the language when it looks like a
// language tag, otherwise the whole text is the name. Surrounding white space is dropped.
func ParseAlias(s string) Alias {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "@"); i > 0 && langTag.MatchString(s[i+1:]) {
		return Alias{Name: strings.TrimSpace(s[:i]), Lang: s[i+1:]}
	}
	return Alias{Name: s}
}

// ParseReference reads `type=target`. problem is empty when it is a reference of a core type.
func ParseReference(s string) (ref Reference, problem string) {
	typ, target, found := strings.Cut(s, "=")
	switch {
	case !found || typ == "" || target == "":
		return ref, fmt.Sprintf("reference %q: use type=target", s)
	case !slices.Contains(ReferenceTypes, typ):
		return ref, fmt.Sprintf("reference %q: type %q is none of %s", s, typ, strings.Join(ReferenceTypes, ", "))
	}
	return Reference{Type: typ, Target: target}, ""
}

// parent finds the ID of the one term or term reference that q names. A term may not be approved
// under a draft parent (R11).
func (r *Register) parent(q, status string) (id, problem string) {
	var hits []Hit
	for _, h := range r.Lookup(q).Hits {
		if h.Record.Kind == KindTerm || h.Record.Kind == KindTermRef {
			hits = append(hits, h)
		}
	}
	switch len(hits) {
	case 0:
		return "", fmt.Sprintf("parent %q: no term in this register (a foreign term is reached through its term reference)", q)
	case 1:
		if status == StatusApproved && hits[0].Record.Kind == KindTerm && hits[0].Record.Status != StatusApproved {
			return "", fmt.Sprintf("parent %q: %s is draft; an approved term needs an approved parent", q, hits[0].Handle)
		}
		return hits[0].Record.ID, ""
	}
	var shown []string
	for _, h := range hits {
		shown = append(shown, h.Handle+"#"+h.Record.ID)
	}
	return "", fmt.Sprintf("parent %q is ambiguous: %s", q, strings.Join(shown, ", "))
}

// word is one name, alias or avoid entry of a term.
type word struct{ text, kind string }

func wordsOf(rec *Record) []word {
	ws := []word{{rec.Name, "name"}}
	for _, a := range rec.Aliases {
		ws = append(ws, word{a.Name, "alias"})
	}
	for _, a := range rec.Avoid {
		ws = append(ws, word{a, "avoid entry"})
	}
	return ws
}

// sameWord is D78 and D101: equal ignoring case, or giving the same slug. The language plays no part.
func sameWord(a, b string) bool {
	return strings.EqualFold(a, b) || (Slug(a) != "" && Slug(a) == Slug(b))
}

// wordRefusals refuses every word of rec that it lists twice or that another term holds.
func (p *Plan) wordRefusals(rec *Record) {
	mine := wordsOf(rec)
	for i, w := range mine {
		if j := slices.IndexFunc(mine[:i], func(o word) bool { return sameWord(w.text, o.text) }); j >= 0 {
			msg := fmt.Sprintf("%s %q repeats %s %q of the same term", w.kind, w.text, mine[j].kind, mine[j].text)
			if w.kind == "avoid entry" || mine[j].kind == "avoid entry" {
				msg += "; a term's own name or alias is no avoid entry"
			}
			p.refuse(msg, "")
		}
	}
	for i := range p.reg.Records {
		other := &p.reg.Records[i]
		if other.Kind != KindTerm {
			continue
		}
		theirs := wordsOf(other)
		for _, w := range mine {
			if j := slices.IndexFunc(theirs, func(o word) bool { return sameWord(w.text, o.text) }); j >= 0 {
				term := p.reg.HandleOf(other) + "#" + other.ID
				p.refuse(fmt.Sprintf("%s %q is taken: %s %q of %s", w.kind, w.text, theirs[j].kind, theirs[j].text, term), term)
			}
		}
	}
}

// freeID gives an ID that no record holds, tombstones included, and no change of the plan uses
// (R40, R47): a random start, then the next free one.
func (p *Plan) freeID() (string, bool) {
	start := randomStart()
	for i := range 0x10000 {
		id := fmt.Sprintf("%04x", (start+i)&0xffff)
		if len(p.reg.ByID(id)) == 0 && !slices.ContainsFunc(p.Changes, func(c Change) bool { return c.ID == id }) {
			return id, true
		}
	}
	return "", false
}
