package spec

import (
	"time"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
)

// Absent reports a value that says nothing (OKF §11.2 rule 1): missing, null, an empty string or an
// empty list. Blank text such as "  " and an empty mapping are values.
func Absent(n *yaml.Node) bool {
	switch {
	case frontmatter.IsNull(n):
		return true
	case isStr(n):
		return frontmatter.ScalarText(n) == ""
	case frontmatter.IsSeq(n):
		return len(frontmatter.Elems(n)) == 0
	}
	return false
}

// AsList reads a value as a list (OKF §11.2 rule 2): the items of a list, one item for any other
// present value, none for an absent one. The slice may share the tree.
func AsList(n *yaml.Node) []*yaml.Node {
	switch {
	case Absent(n):
		return nil
	case frontmatter.IsSeq(n):
		return frontmatter.Elems(n)
	}
	return []*yaml.Node{frontmatter.Deref(n)}
}

// VerifiedEntries is the `verified` entries of a frontmatter read through AsList, a bare mapping
// counting as one entry (OKF §5.2, §11.2). ok is false when `verified` is neither a mapping nor a
// list; an empty list gives no entries and ok true. The items come back as written, so a caller
// checks them with frontmatter.IsMap. The slice is shared with the tree.
func VerifiedEntries(fm *yaml.Node) (entries []*yaml.Node, ok bool) {
	value := frontmatter.Lookup(fm, "verified")
	return AsList(value), frontmatter.IsMap(value) || frontmatter.IsSeq(value)
}

// VerifiedIsWellFormed is Python verified_is_well_formed: `verified` is a mapping or a list of
// mappings (OKF §5.2); an absent key is not.
func VerifiedIsWellFormed(fm *yaml.Node) bool {
	entries, ok := VerifiedEntries(fm)
	if !ok {
		return false
	}
	for _, entry := range entries {
		if !frontmatter.IsMap(entry) {
			return false
		}
	}
	return true
}

// TrustTier is Python trust_tier (OKF §5.3), from the current verification events: an event counts
// when it has a valid actor `by` and a parseable `at`, and `at` is not before `generated.at` (a
// missing or unparseable `generated.at` makes every event current). "human-reviewed" when a
// counted actor has the scheme `human`, "machine-confirmed" for any other counted actor, else
// "unverified".
func TrustTier(fm *yaml.Node) string {
	entries, _ := VerifiedEntries(fm)
	generatedAt, hasGenerated := ParseTimestamp(frontmatter.Lookup(frontmatter.Lookup(fm, "generated"), "at"))
	tier := "unverified"
	for _, entry := range entries {
		kind, _, ok := ParseActor(frontmatter.Lookup(entry, "by"))
		at, parsed := ParseTimestamp(frontmatter.Lookup(entry, "at"))
		if !ok || !parsed || hasGenerated && at.Before(generatedAt) {
			continue
		}
		if kind == "human" {
			return "human-reviewed"
		}
		tier = "machine-confirmed"
	}
	return tier
}

// VerifiedBeforeChange reports that the concept has verification events and that every one of them
// (a valid actor `by` and a parseable `at`) is older than `generated.at`: the content changed after
// it was verified, so the tier falls back to "unverified" (OKF §5.3). False without a parseable
// `generated.at`.
func VerifiedBeforeChange(fm *yaml.Node) bool {
	entries, _ := VerifiedEntries(fm)
	generatedAt, hasGenerated := ParseTimestamp(frontmatter.Lookup(frontmatter.Lookup(fm, "generated"), "at"))
	if !hasGenerated {
		return false
	}
	seen := false
	for _, entry := range entries {
		_, _, ok := ParseActor(frontmatter.Lookup(entry, "by"))
		at, parsed := ParseTimestamp(frontmatter.Lookup(entry, "at"))
		if !ok || !parsed {
			continue
		}
		if !at.Before(generatedAt) {
			return false
		}
		seen = true
	}
	return seen
}

// The states Staleness returns.
const (
	Fresh     = "fresh"
	Stale     = "stale"
	Malformed = "malformed"
)

// Staleness is the freshness of a concept (OKF §5.5, §11.2), from `stale_after` alone: Stale when it
// parses as a timestamp and now has reached it, Fresh when it is absent (missing, null or empty) or
// not yet reached, Malformed when it is present and does not parse. A malformed value is never fresh.
func Staleness(fm *yaml.Node, now time.Time) string {
	value := frontmatter.Lookup(fm, "stale_after")
	if Absent(value) {
		return Fresh
	}
	at, ok := ParseTimestamp(value)
	switch {
	case !ok:
		return Malformed
	case now.Before(at):
		return Fresh
	}
	return Stale
}

// TrustFields is the `tier` and `staleness` values every concept record of `--json` output
// carries, in that order.
func TrustFields(fm *yaml.Node, now time.Time) (tier, staleness string) {
	return TrustTier(fm), Staleness(fm, now)
}
