package glossary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Enumerations from terms (R26, D7, D44, D62, D102): an extension field of type `enum` names an
// origin term `handle#id` (enum_from); its values are the child terms of the origin, or all
// descendants with enum_depth = "descendants", optionally only those with a status of enum_status.
// The values are read from the origin as it is now, so nothing in the dependent register follows
// a change of the origin. A value is `handle#id` of a term of the origin register.

// registerOf is the register of the set with this scope, nil when the set holds none.
func (s *Set) registerOf(scope string) *Register {
	if s.Own.Scope == scope {
		return s.Own
	}
	for _, r := range s.Others {
		if r.Scope == scope {
			return r
		}
	}
	return nil
}

// enumSpace is the subtree an enumeration field draws its values from, before the status filter,
// the draft rule and the reference rule are applied.
type enumSpace struct {
	reg     *Register
	origin  *Record   // nil when the origin term is removed, missing or a foreign draft
	members []*Record // the terms of reg below the origin, down to the depth of the field
	missing string    // scope of the origin register when the set does not hold it
}

func (f Field) enumDepth() string {
	if f.EnumDepth == "" {
		return "children"
	}
	return f.EnumDepth
}

// enumSpace reads the origin of the field. A field whose enum_from is no pointer (a fault that
// validate schema reports) has no origin and no members.
func (s *Set) enumSpace(f Field) enumSpace {
	var sp enumSpace
	m := pointer.FindStringSubmatch(f.EnumFrom)
	if m == nil {
		return sp
	}
	if sp.reg = s.registerOf(m[1]); sp.reg == nil {
		sp.missing = m[1]
		return sp
	}
	for _, rec := range sp.reg.ByID(m[2]) {
		if rec.Kind != KindTerm {
			continue
		}
		if s.inView(rec) {
			sp.origin = rec
		}
	}
	if sp.origin == nil {
		return sp
	}
	seen := map[*Record]bool{sp.origin: true}
	for queue := []*Record{sp.origin}; len(queue) > 0; queue = queue[1:] {
		parent := queue[0]
		for i := range sp.reg.Records {
			c := &sp.reg.Records[i]
			if c.Kind != KindTerm || seen[c] || !slices.ContainsFunc(c.Parents, func(id string) bool { return s.pointsAt(sp.reg, id, parent) }) {
				continue
			}
			seen[c] = true
			sp.members = append(sp.members, c)
			if f.enumDepth() == "descendants" {
				queue = append(queue, c)
			}
		}
	}
	return sp
}

// enumWhy is the reason a value is no value of an enumeration field in two wordings: Raw, the short
// text of the write verbs and the dependent check, and Plain, for a reader of `validate data` who
// does not know the register model. Both are empty when the value is one.
type enumWhy struct{ Raw, Plain string }

// enumReason says why a term below the origin is no value of the field, "" when it is one. A
// foreign draft is none (R5, D62), nor a term whose status the field filters out. With needRef a
// foreign term must also be one this register sees through a reference (D40, D102).
func (s *Set) enumReason(f Field, sp enumSpace, rec *Record, needRef bool) string {
	return s.enumReasonOf(f, sp, rec, needRef).Raw
}

func (s *Set) enumReasonOf(f Field, sp enumSpace, rec *Record, needRef bool) enumWhy {
	foreign := sp.reg != s.Own
	if foreign {
		if _, ok := s.foreignOrigin(rec, true); !ok {
			return enumWhy{fmt.Sprintf("is a draft of register %s: a foreign draft is no value", sp.reg.Scope),
				fmt.Sprintf("is still a draft in register %s, and drafts of other registers are not allowed as values", sp.reg.Scope)}
		}
	}
	if len(f.EnumStatus) > 0 && !slices.Contains(f.EnumStatus, rec.Status) {
		return enumWhy{fmt.Sprintf("has status %s; the field takes %s", rec.Status, strings.Join(f.EnumStatus, ", ")),
			fmt.Sprintf("has the status %s, but the field accepts only terms with the status %s", rec.Status, strings.Join(f.EnumStatus, " or "))}
	}
	if foreign && needRef {
		if _, ok := s.foreignOrigin(rec, false); !ok {
			return enumWhy{fmt.Sprintf("is a term of register %s that this register does not reference: reference it first (okf glossary reference)", sp.reg.Scope),
				fmt.Sprintf("is a term of register %s, which this register does not reference yet", sp.reg.Scope)}
		}
	}
	return enumWhy{}
}

// Allowed is the set of values an enumeration field allows from the current state of its origin:
// the `handle#id` of each term below the origin to the depth of the field, with the status the
// field filters by, foreign drafts left out. A value on a foreign term must in addition run
// through a reference that makes the term visible (see enumProblem). available is false when the
// register of the origin is not on this host, so the values are unknown.
func (s *Set) Allowed(f Field) (values []string, available bool) {
	sp := s.enumSpace(f)
	for _, rec := range sp.members {
		if s.enumReason(f, sp, rec, false) == "" {
			values = append(values, sp.reg.HandleOf(rec)+"#"+rec.ID)
		}
	}
	return values, sp.missing == ""
}

// enumProblem says why value is no value of the field, "" when it is one: not a child (or
// descendant) of the origin because it was deleted or moved out, a foreign draft, a status the
// field filters out, or a foreign term the register does not reference. The origin term itself
// being gone is a problem of every value. Callers handle sp.missing before.
func (s *Set) enumProblem(f Field, sp enumSpace, value string) string {
	return s.enumWhyOf(f, sp, value).Raw
}

// enumWhyOf is enumProblem in both wordings.
func (s *Set) enumWhyOf(f Field, sp enumSpace, value string) enumWhy {
	m := pointer.FindStringSubmatch(value)
	if m == nil {
		return enumWhy{fmt.Sprintf("%q is no handle#id of a term", value),
			fmt.Sprintf("the value %q is not written as the name and the ID of a term, like demo.trm.colour#1a2b", value)}
	}
	if sp.origin == nil {
		return enumWhy{fmt.Sprintf("%s: the origin term %s is removed or not visible", value, f.EnumFrom),
			fmt.Sprintf("the term %s, which the field takes its values from, was removed or cannot be seen", f.EnumFrom)}
	}
	if m[1] == sp.reg.Scope {
		for _, rec := range sp.members {
			if rec.ID != m[2] {
				continue
			}
			if why := s.enumReasonOf(f, sp, rec, true); why.Raw != "" {
				return enumWhy{value + " " + why.Raw, "the term " + value + " " + why.Plain}
			}
			return enumWhy{}
		}
		for _, rec := range sp.reg.ByID(m[2]) {
			if rec.Kind == KindRemoved {
				return enumWhy{fmt.Sprintf("%s was removed in register %s", value, sp.reg.Scope),
					fmt.Sprintf("the term %s was removed from register %s", value, sp.reg.Scope)}
			}
		}
	}
	word, words := "child", "children"
	if f.enumDepth() == "descendants" {
		word, words = "descendant", "descendants"
	}
	plain := fmt.Sprintf("the term %s is not a %s of %s", value, word, f.EnumFrom)
	if m[2] == sp.origin.ID && m[1] == sp.reg.Scope {
		plain = fmt.Sprintf("%s is the term the field starts from, and the field accepts only its %s", value, words)
	}
	return enumWhy{fmt.Sprintf("%s is not a %s of %s", value, word, f.EnumFrom), plain}
}

// enumValues applies the enumeration assignments of `set` to the term: every value is checked
// against the origin (a refusal names the field and the reason), an empty value removes the field.
func (p *Plan) enumValues(s *Set, rec *Record, vals map[string]string) {
	for _, f := range p.reg.schema().Kinds[KindTerm] {
		v, ok := vals[f.Name]
		if !ok || f.Type != "enum" {
			continue
		}
		v = strings.TrimSpace(v)
		extra := maps.Clone(rec.Extra)
		switch {
		case v == "" && f.Required:
			p.refuse(fmt.Sprintf("%s: required field cannot be emptied", f.Name), "")
			continue
		case v == "":
			delete(extra, f.Name)
		default:
			sp := s.enumSpace(f)
			if sp.missing != "" {
				p.refuse(fmt.Sprintf("%s: register %s, the origin of the values, is not available on this host", f.Name, sp.missing), "")
				continue
			}
			if why := s.enumProblem(f, sp, v); why != "" {
				p.refuse(fmt.Sprintf("%s: %s", f.Name, why), "")
				continue
			}
			if extra == nil {
				extra = map[string]any{}
			}
			extra[f.Name] = v
		}
		rec.Extra = extra
	}
}
