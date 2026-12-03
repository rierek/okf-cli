package spec

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
)

// timestampRE is the text of a §5 timestamp: an RFC 3339 date-time with an offset, or a full-date.
// The digits are ASCII; the offset is hh 00-23, mm 00-59; the calendar and clock values are checked by the parse.
var timestampRE = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}(?:[Tt][0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]+)?(?:[Zz]|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9]))?$`)

// dateOnlyLen is the length of a full-date `YYYY-MM-DD`.
const dateOnlyLen = len("2006-01-02")

// ParseTimestampText is the instant of a §5 timestamp text: an RFC 3339 date-time with an offset
// (`T` and `Z` in either case) or a full-date, which is 00:00:00 UTC of that day. ok is false for
// every other text, an offset-less date-time included, so a missing offset is never read as UTC.
//
// Compare the results as instants (Equal, Before, After), never with ==.
func ParseTimestampText(s string) (time.Time, bool) {
	if !timestampRE.MatchString(s) {
		return time.Time{}, false
	}
	layout := "2006-01-02"
	if len(s) > dateOnlyLen {
		s = strings.ToUpper(s) // Go reads only `T` and `Z` in upper case
		layout = time.RFC3339
	}
	t, err := time.Parse(layout, s)
	return t, err == nil
}

// ParseTimestamp is the instant of a frontmatter scalar, quoted or plain, whose text is a §5
// timestamp (ParseTimestampText). A number, a list, a mapping and every other value gives ok false.
func ParseTimestamp(n *yaml.Node) (time.Time, bool) {
	if tag := frontmatter.Tag(n); tag != "!!str" && tag != "!!timestamp" {
		return time.Time{}, false
	}
	return ParseTimestampText(frontmatter.Deref(n).Value)
}

// IsDateOnly reports whether n is a timestamp in the full-date form (00:00:00 UTC).
func IsDateOnly(n *yaml.Node) bool {
	_, ok := ParseTimestamp(n)
	return ok && len(frontmatter.Deref(n).Value) == dateOnlyLen
}

// pinned is the instant PinClock fixed; the zero time means the wall clock.
var pinned time.Time

// PinClock fixes the clock Utcnow reads to t (`--as-of`); the zero time restores the wall clock.
// Call it once before the command runs.
func PinClock(t time.Time) { pinned = t.UTC().Truncate(time.Microsecond) }

// Utcnow is Python utcnow: the instant of a call, in UTC and at microsecond resolution, the one
// clock of every comparison with `stale_after`, or the instant of PinClock.
func Utcnow() time.Time {
	if !pinned.IsZero() {
		return pinned
	}
	return time.Now().UTC().Truncate(time.Microsecond)
}

// Isoformat is Python datetime.isoformat() of an aware datetime: `YYYY-MM-DDTHH:MM:SS[.ffffff]`
// and the offset as `+HH:MM[:SS]`, `+00:00` for UTC (never `Z`, which time.RFC3339 would write).
func Isoformat(t time.Time) string {
	s := t.Format("2006-01-02T15:04:05")
	if micro := t.Nanosecond() / 1000; micro != 0 {
		s += fmt.Sprintf(".%06d", micro)
	}
	_, offset := t.Zone()
	sign := '+'
	if offset < 0 {
		sign, offset = '-', -offset
	}
	s += fmt.Sprintf("%c%02d:%02d", sign, offset/3600, offset%3600/60)
	if seconds := offset % 60; seconds != 0 {
		s += fmt.Sprintf(":%02d", seconds)
	}
	return s
}
