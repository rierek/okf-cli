package glossary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// StaleHandle is a pointer `handle#id` of the own register to an entry of another register whose
// handle is no longer the one the ID has there: the origin renamed the entry (R13). The ID still
// finds it; From is the pointer as held, To the pointer with the current handle.
type StaleHandle struct {
	Record   *Record // the record of the own register that holds the pointer
	Field    string  // the field of the record: `target` of a reference, or an extension field
	From, To string
}

// mapPointers is rec with every pointer of the fields that want selects replaced by fn of the
// field and its value. The extra fields are copied before the first change, so rec as read stays
// as it was.
func (r *Register) mapPointers(rec Record, want func(Field) bool, fn func(Field, string) string) Record {
	out := rec
	cloned := false
	for _, f := range r.schema().Kinds[rec.Kind] {
		if (f.Type != "pointer" && f.Type != "pointers") || !want(f) {
			continue
		}
		if !f.Ext { // the core pointer is the target of a reference
			if f.Name == "target" {
				out.Target = fn(f, rec.Target)
			}
			continue
		}
		var nv any
		changed := false
		switch val := rec.Extra[f.Name].(type) {
		case string:
			s := fn(f, val)
			nv, changed = s, s != val
		case []any:
			items := slices.Clone(val)
			for i, item := range items {
				if s, ok := item.(string); ok {
					items[i] = fn(f, s)
					changed = changed || items[i] != item
				}
			}
			nv = items
		}
		if !changed {
			continue
		}
		if !cloned {
			out.Extra, cloned = maps.Clone(rec.Extra), true
		}
		out.Extra[f.Name] = nv
	}
	return out
}

// foreignPointer selects the fields that hold a pointer to another register.
func foreignPointer(f Field) bool { return f.Scope == "foreign" }

// pointerNow is the pointer to the entry of another register that value names, with the handle its
// ID has now. unavailable is the scope of the register the set does not hold. A value that is no
// pointer, names the own register, or names an ID the register lacks stays as it is.
func (s *Set) pointerNow(value string) (now, unavailable string) {
	m := pointer.FindStringSubmatch(value)
	if m == nil || m[1] == s.Own.Scope {
		return value, ""
	}
	i := slices.IndexFunc(s.Others, func(r *Register) bool { return r.Scope == m[1] })
	if i < 0 {
		return value, m[1]
	}
	for _, rec := range s.Others[i].ByID(m[2]) {
		h := s.Others[i].HandleOf(rec)
		if _, shown := s.foreignOrigin(rec, true); h != "" && shown { // a foreign draft stays out of view (R5)
			return h + "#" + m[2], ""
		}
	}
	return value, ""
}

// healed is rec with the stale handle of every pointer to another register replaced by the
// current one.
func (s *Set) healed(rec Record) Record {
	return s.Own.mapPointers(rec, foreignPointer, func(_ Field, v string) string {
		now, _ := s.pointerNow(v)
		return now
	})
}

// StaleHandles lists every pointer of the own register to another register whose handle is stale,
// in record order, and the scopes (sorted) of the registers the pointers name that the set does
// not hold: their pointers cannot be checked.
func (s *Set) StaleHandles() (stale []StaleHandle, unavailable []string) {
	for i := range s.Own.Records {
		rec := &s.Own.Records[i]
		s.Own.mapPointers(*rec, foreignPointer, func(f Field, v string) string {
			now, missing := s.pointerNow(v)
			if missing != "" && !slices.Contains(unavailable, missing) {
				unavailable = append(unavailable, missing)
			}
			if now != v {
				stale = append(stale, StaleHandle{Record: rec, Field: f.Name, From: v, To: now})
			}
			return v
		})
	}
	slices.Sort(unavailable)
	return stale, unavailable
}

// SkipNotes are the notes for the scopes StaleHandles could not check, one per scope. A scope that
// OpenAll already skipped with a note of its own keeps that note and gets none here.
func (s *Set) SkipNotes(scopes []string) []string {
	var notes []string
	for _, sk := range s.unreached(scopes) {
		notes = append(notes, fmt.Sprintf("skip register '%s': %s", sk.Scope, sk.Reason))
	}
	return notes
}

// unreached says, for each scope the set does not hold, why: the structured form of SkipNotes.
func (s *Set) unreached(scopes []string) []Skip {
	mapping, _ := hostMapping() // a faulty user config fails the include step of OpenAll already
	var out []Skip
	for _, scope := range scopes {
		switch _, mapped := mapping[scope]; {
		case slices.ContainsFunc(s.Notes, func(n string) bool { return strings.HasPrefix(n, "skip register '"+scope+"':") }):
		case s.Published: // a KC root reads only its [register.copies], the host mapping does not count
			out = append(out, Skip{scope, "not in [register.copies]"})
		case mapped:
			out = append(out, Skip{scope, "not in [register] include of .okf.toml"})
		default:
			out = append(out, Skip{scope, "no entry in okf.config.toml"})
		}
	}
	return out
}

// PlanHeal plans the register change of `update` (R13): every stale handle of a pointer to another
// register becomes the current one. The plan holds no change when no handle is stale; stale lists
// the pointers it changes.
func (s *Set) PlanHeal() (p *Plan, stale []StaleHandle) {
	p = s.Own.newPlan("update")
	stale, _ = s.StaleHandles()
	now := make(map[string]string, len(stale)) // a pointer reads the same wherever it stands
	for _, st := range stale {
		now[st.From] = st.To
	}
	for i := range s.Own.Records {
		rec := &s.Own.Records[i]
		healed := s.Own.mapPointers(*rec, foreignPointer, func(_ Field, v string) string {
			if to, ok := now[v]; ok {
				return to
			}
			return v
		})
		if healed.JSON() != rec.JSON() {
			p.Changes = append(p.Changes, Change{Op: OpReplace, ID: rec.ID, Entry: &healed, at: rec.Line})
		}
	}
	return p, stale
}

// ApplyUpdate writes the healed register and the regenerated documents in one write plan: each is
// checked against the text the plan was made from first, and nothing is written when one has
// changed (drift). Everything written lies in the root. heal may be nil: documents only.
func ApplyUpdate(root string, heal *Plan, edits []*DocEdit) error {
	if heal == nil || len(heal.Changes) == 0 {
		return ApplyDocs(root, edits)
	}
	return heal.applyWith(root, edits)
}

// ambiguousHits is the entries of the given kinds that the query finds over the registers of the
// set (an ID, a handle or a name, as Lookup reaches them), own and foreign. Several hits refuse
// the plan and list every hit (R1); ambiguous is then true.
func (s *Set) ambiguousHits(p *Plan, role, query string, kinds ...Kind) (hits []Hit, ambiguous bool) {
	for _, h := range s.Lookup(query, false).Hits {
		if slices.Contains(kinds, h.Record.Kind) {
			hits = append(hits, h)
		}
	}
	hits = s.mergeReferencePairs(hits, true)
	if len(hits) > 1 {
		p.refuse(fmt.Sprintf("%s %q is ambiguous: %s", role, query, strings.Join(hitNames(hits), ", ")), "")
		return hits, true
	}
	return hits, false
}

// mergeReferencePairs merges the two hits of one entry: an own term or collection reference and
// the foreign entry it points at straight, both found by a query that fits what they share (an ID,
// the name of a collection reference). A write that needs an own entry keeps the reference
// (keepOwn); `reference` keeps the target.
func (s *Set) mergeReferencePairs(hits []Hit, keepOwn bool) []Hit {
	found := slices.Clone(hits)
	pair := func(foreign, ref Hit) bool {
		return foreign.Register != s.Own && ref.Register == s.Own && s.directReference(foreign.Record) == ref.Record
	}
	return slices.DeleteFunc(hits, func(h Hit) bool {
		return slices.ContainsFunc(found, func(o Hit) bool {
			if keepOwn {
				return pair(h, o)
			}
			return pair(o, h)
		})
	})
}
