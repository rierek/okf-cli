package glossary

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Match is how a query reached an entry, strongest first.
type Match string

// The ways a query reaches an entry.
const (
	MatchID     Match = "id"
	MatchHandle Match = "handle"
	MatchName   Match = "name"
	MatchAlias  Match = "alias"
	MatchAvoid  Match = "avoid" // a discouraged name: the entry is the right one to use
)

// OriginOwn is the origin of an entry of the own register.
const OriginOwn = "own"

// Hit is one entry a query found.
type Hit struct {
	Record *Record
	Handle string
	Scope  string
	Origin string
	Match  Match
}

// Result is the outcome of a lookup. Removed holds the tombstones of a queried ID that no live
// entry answers to; Notes are the warnings for the caller to show.
type Result struct {
	Hits    []Hit
	Removed []*Record
	Notes   []string
}

var (
	idPattern = regexp.MustCompile(`^[0-9a-f]{4}$`)
	// pointer is the form `handle#id`: inside the scope the ID decides, the slug is a hint.
	pointer = regexp.MustCompile(`^([a-z][a-z0-9-]*)(?:\.[a-z0-9.-]*)?#([0-9a-f]{4})$`)
)

// Lookup finds the entries of the register that a query names: by ID, handle (`handle#id` too),
// name, alias or discouraged name. Every match is a hit, in ID order; a discouraged name adds a
// note. A query that names the ID of a tombstone and nothing else answers with that tombstone.
func (r *Register) Lookup(query string) Result {
	var res Result
	wantID := ""
	if m := pointer.FindStringSubmatch(query); m != nil {
		if m[1] != r.Scope {
			return res
		}
		wantID = m[2]
	} else if idPattern.MatchString(query) {
		wantID = query
	}
	for i := range r.Records {
		rec := &r.Records[i]
		if rec.Kind == KindRemoved {
			continue
		}
		how, ok := r.match(rec, query, wantID)
		if !ok {
			continue
		}
		res.Hits = append(res.Hits, Hit{Record: rec, Handle: r.HandleOf(rec), Scope: r.Scope, Origin: OriginOwn, Match: how})
		if how == MatchAvoid {
			res.Notes = append(res.Notes, fmt.Sprintf("%q is a discouraged name: use %s (%s)", query, rec.Name, r.HandleOf(rec)))
		}
	}
	if len(res.Hits) == 0 && wantID != "" {
		for _, rec := range r.ByID(wantID) {
			if rec.Kind == KindRemoved {
				res.Removed = append(res.Removed, rec)
			}
		}
	}
	return res
}

func (r *Register) match(rec *Record, query, wantID string) (Match, bool) {
	if wantID != "" && rec.ID == wantID {
		return MatchID, true
	}
	if h := r.HandleOf(rec); h != "" && (query == h || query == rec.Handle) {
		return MatchHandle, true
	}
	same := func(name string) bool { return strings.EqualFold(name, query) }
	switch {
	case rec.Name != "" && same(rec.Name):
		return MatchName, true
	case slices.ContainsFunc(rec.Aliases, func(a Alias) bool { return same(a.Name) }):
		return MatchAlias, true
	case slices.ContainsFunc(rec.Avoid, same):
		return MatchAvoid, true
	}
	return "", false
}
