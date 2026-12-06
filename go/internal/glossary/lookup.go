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

// The origins of a hit: an entry of the own register, of a register the own register references
// (a term or collection reference points at it), or of an included register it does not reference.
const (
	OriginOwn        = "own"
	OriginReferenced = "referenced"
	OriginAvailable  = "available"
	OriginPublished  = "published" // an entry of a register published into the KC root
)

// Hit is one entry a query found.
type Hit struct {
	Record   *Record
	Register *Register // the register the entry was read from
	Handle   string
	Scope    string
	Origin   string
	Match    Match
	// Via is the own term reference that brings a referenced entry into view: the direct one, else
	// the one whose subtree reach holds it (Branch is true).
	Via    *Record
	Branch bool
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
	// handleHead is the scope part of a handle `<scope>.<trm|col>.<slug>`.
	handleHead = regexp.MustCompile(`^([a-z][a-z0-9-]*)\.(?:trm|col)\.`)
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
		res.Hits = append(res.Hits, Hit{Record: rec, Register: r, Handle: r.HandleOf(rec), Scope: r.Scope, Origin: OriginOwn, Match: how})
		if how == MatchAvoid {
			res.Notes = append(res.Notes, discouragedNote(query, r, rec))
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
	if h := r.HandleOf(rec); h != "" && (query == h || (query == rec.Handle && queryScope(query) == r.Scope)) {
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

// queryScope is the scope a query names, `handle#id` or a bare handle; "" when it names none. Across
// registers the scope part of a handle is binding (R40).
func queryScope(query string) string {
	if m := pointer.FindStringSubmatch(query); m != nil {
		return m[1]
	}
	if m := handleHead.FindStringSubmatch(query); m != nil {
		return m[1]
	}
	return ""
}

func discouragedNote(query string, r *Register, rec *Record) string {
	return fmt.Sprintf("%q is a discouraged name: use %s (%s)", query, rec.Name, r.HandleOf(rec))
}
