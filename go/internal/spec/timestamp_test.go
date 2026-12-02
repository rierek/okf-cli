package spec

import (
	"testing"
	"time"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
)

func TestParseTimestampText(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string // RFC 3339 in UTC; "" is not a timestamp
	}{
		{"2026-12-01T10:30:00Z", "2026-12-01T10:30:00Z"},
		{"2026-12-01t10:30:00z", "2026-12-01T10:30:00Z"},
		{"2026-12-01T10:30:00.123456789Z", "2026-12-01T10:30:00.123456789Z"},
		{"2026-12-01T10:30:00.1234567891234Z", "2026-12-01T10:30:00.123456789Z"},
		{"2026-12-01T10:30:00+05:30", "2026-12-01T05:00:00Z"},
		{"2026-12-01T10:30:00-00:00", "2026-12-01T10:30:00Z"},
		{"2026-12-01T00:00:00-08:00", "2026-12-01T08:00:00Z"},
		{"2026-12-01", "2026-12-01T00:00:00Z"},
		{"2024-02-29", "2024-02-29T00:00:00Z"},
		{"2024-02-29T23:59:59Z", "2024-02-29T23:59:59Z"},
		{"2026-02-29", ""},
		{"2026-02-29T00:00:00Z", ""},
		{"2026-13-01", ""},
		{"2026-04-31", ""},
		{"2026-12-01T24:00:00Z", ""},
		{"2026-12-01T10:60:00Z", ""},
		{"2026-12-01T10:30:60Z", ""},
		{"2026-12-01T10:30:00", ""},       // no offset
		{"2026-12-01 10:30:00Z", ""},      // space instead of T
		{"2026-12-01T10:30:00+24:00", ""}, // offset hour out of range
		{"2026-12-01T10:30:00+23:60", ""}, // offset minute out of range
		{"2026-12-01T10:30:00+23:59", "2026-11-30T10:31:00Z"},
		{"2026-12-01T10:30:00+0530", ""}, // offset without colon
		{"2026-12-01T10:30:00+05", ""},   // hour-only offset
		{"2026-12-01T10:30Z", ""},        // no seconds
		{"2026-12-01T10:30:00.Z", ""},    // empty fraction
		{"2026-W49-2", ""},               // week date
		{"2026-1-5T1:2:3Z", ""},          // short fields
		{"2026-12-01T10:30:00Z ", ""},    // trailing space
		{"٢٠٢٦-١٢-٠١", ""},               // non-ASCII digits
		{"", ""},
	} {
		got, ok := ParseTimestampText(c.in)
		if want := c.want != ""; ok != want {
			t.Errorf("ParseTimestampText(%q) ok = %v, want %v", c.in, ok, want)
			continue
		}
		if ok && !got.Equal(mustTime(t, c.want)) {
			t.Errorf("ParseTimestampText(%q) = %s, want %s", c.in, got.UTC().Format(time.RFC3339Nano), c.want)
		}
	}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestParseTimestampNode(t *testing.T) {
	const fm = "at: 2026-12-01T10:30:00Z\nq: '2026-12-01T10:30:00Z'\nd: 2026-12-01\n" +
		"qd: \"2026-12-01\"\nn: 20261201\nf: 1.5\nb: true\nnull:\nl: [2026-12-01]\nm: {a: 2026-12-01}\n" +
		"space: 2026-12-01 10:30:00Z\nnooff: 2026-12-01T10:30:00\nweek: 2026-W49-2\nshort: 2026-1-5T1:2:3Z\n"
	root := frontmatter.Read("---\n" + fm + "---\n").Data()
	for key, want := range map[string]bool{
		"at": true, "q": true, "d": true, "qd": true,
		"n": false, "f": false, "b": false, "null": false, "l": false, "m": false,
		"space": false, "nooff": false, "week": false, "short": false, "absent": false,
	} {
		if _, ok := ParseTimestamp(frontmatter.Lookup(root, key)); ok != want {
			t.Errorf("ParseTimestamp(%s) ok = %v, want %v", key, ok, want)
		}
	}
	for key, want := range map[string]bool{"at": false, "q": false, "d": true, "qd": true, "n": false, "absent": false} {
		if got := IsDateOnly(frontmatter.Lookup(root, key)); got != want {
			t.Errorf("IsDateOnly(%s) = %v, want %v", key, got, want)
		}
	}
}
