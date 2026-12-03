package spec

import (
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
)

func TestParseActorText(t *testing.T) {
	for _, c := range []struct {
		in, kind, text string
		ok             bool
	}{
		{"human:erik", "human", "erik", true},
		{"process:ci", "process", "ci", true},
		{"team:fpa", "team", "fpa", true},
		{"urn:x", "urn", "x", true},
		{"a/b", "producer", "a/b", true},
		{"claude/4.5", "producer", "claude/4.5", true},
		{"a/b:c", "producer", "a/b:c", true},
		{"x:y/z", "x", "y/z", true},
		{"a+b.c-d:e", "a+b.c-d", "e", true},
		{"human:", "", "", false},
		{"human: a", "", "", false},
		{" human:a", "", "", false},
		{"x y/z", "", "", false},
		{"/b", "", "", false},
		{"a/", "", "", false},
		{":a", "", "", false},
		{"1x:a", "", "", false},
		{"a_b:c", "", "", false},
		{"plain", "", "", false},
		{"", "", "", false},
	} {
		kind, text, ok := ParseActorText(c.in)
		if kind != c.kind || text != c.text || ok != c.ok {
			t.Errorf("ParseActorText(%q) = %q, %q, %v; want %q, %q, %v", c.in, kind, text, ok, c.kind, c.text, c.ok)
		}
	}
}

func TestTrustTier(t *testing.T) {
	const gen = "generated: {by: human:a, at: '2026-06-20T00:00:00Z'}\n"
	for _, c := range []struct{ name, fm, want string }{
		{"no verified", "type: X\n", "unverified"},
		{"human event", "verified: {by: human:a, at: 2026-07-01T00:00:00Z}\n", "human-reviewed"},
		{"team event only", "verified: {by: team:fpa, at: 2026-07-01T00:00:00Z}\n", "machine-confirmed"},
		{"producer event only", "verified: {by: bot/1, at: 2026-07-01T00:00:00Z}\n", "machine-confirmed"},
		{"human beats team", "verified:\n  - {by: team:fpa, at: 2026-07-01T00:00:00Z}\n  - {by: human:a, at: 2026-07-01T00:00:00Z}\n", "human-reviewed"},
		{"event before generated.at", gen + "verified: {by: human:a, at: 2026-06-01T00:00:00Z}\n", "unverified"},
		{"event at generated.at", gen + "verified: {by: human:a, at: 2026-06-20T00:00:00Z}\n", "human-reviewed"},
		{"event after generated.at", gen + "verified: {by: team:fpa, at: 2026-06-21T00:00:00Z}\n", "machine-confirmed"},
		{"stale human, current team", gen + "verified:\n  - {by: human:a, at: 2026-06-01T00:00:00Z}\n  - {by: team:fpa, at: 2026-07-01T00:00:00Z}\n", "machine-confirmed"},
		{"unparseable generated.at", "generated: {at: soon}\nverified: {by: human:a, at: 2026-06-01T00:00:00Z}\n", "human-reviewed"},
		{"no generated", "verified: {by: human:a, at: 2026-06-01T00:00:00Z}\n", "human-reviewed"},
		{"missing by", "verified: {at: 2026-07-01T00:00:00Z}\n", "unverified"},
		{"missing at", "verified: {by: human:a}\n", "unverified"},
		{"unparseable at", "verified: {by: human:a, at: yesterday}\n", "unverified"},
		{"offset-less at", "verified: {by: human:a, at: 2026-07-01T00:00:00}\n", "unverified"},
		{"invalid actor", "verified: {by: someone, at: 2026-07-01T00:00:00Z}\n", "unverified"},
		{"non-mapping item", "verified: [x]\n", "unverified"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := TrustTier(frontmatter.Read("---\n" + c.fm + "---\n").Data()); got != c.want {
				t.Errorf("TrustTier = %q, want %q", got, c.want)
			}
		})
	}
}

func TestStaleness(t *testing.T) {
	now := mustTime(t, "2026-12-01T00:00:00Z")
	for _, c := range []struct{ name, fm, want string }{
		{"absent", "type: X\n", Fresh},
		{"null", "stale_after:\n", Fresh},
		{"explicit null", "stale_after: null\n", Fresh},
		{"empty string", "stale_after: ''\n", Fresh},
		{"past", "stale_after: 2026-11-30T23:59:59Z\n", Stale},
		{"future", "stale_after: 2026-12-01T00:00:01Z\n", Fresh},
		{"equal instant", "stale_after: 2026-12-01T00:00:00Z\n", Stale},
		{"date in the past", "stale_after: 2026-11-30\n", Stale},
		{"date today is 00:00 UTC", "stale_after: '2026-12-01'\n", Stale},
		{"date in the future", "stale_after: 2026-12-02\n", Fresh},
		{"unparseable text", "stale_after: soon\n", Malformed},
		{"offset-less", "stale_after: 2026-11-01T00:00:00\n", Malformed},
		{"number", "stale_after: 20261101\n", Malformed},
		{"list", "stale_after: [2026-11-01]\n", Malformed},
		{"blank text", "stale_after: ' '\n", Malformed},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Staleness(frontmatter.Read("---\n"+c.fm+"---\n").Data(), now); got != c.want {
				t.Errorf("Staleness = %q, want %q", got, c.want)
			}
		})
	}
}

func TestVerifiedBeforeChange(t *testing.T) {
	const gen = "generated: {by: human:a, at: '2026-06-20T00:00:00Z'}\n"
	for _, c := range []struct {
		name, fm string
		want     bool
	}{
		{"all events older", gen + "verified: {by: human:a, at: 2026-06-01T00:00:00Z}\n", true},
		{"two older events", gen + "verified:\n  - {by: human:a, at: 2026-06-01T00:00:00Z}\n  - {by: team:x, at: 2026-06-02T00:00:00Z}\n", true},
		{"one current event", gen + "verified:\n  - {by: human:a, at: 2026-06-01T00:00:00Z}\n  - {by: team:x, at: 2026-07-01T00:00:00Z}\n", false},
		{"event at generated.at", gen + "verified: {by: human:a, at: 2026-06-20T00:00:00Z}\n", false},
		{"no events", gen, false},
		{"no generated.at", "verified: {by: human:a, at: 2026-06-01T00:00:00Z}\n", false},
		{"invalid events only", gen + "verified: {by: someone, at: 2026-06-01T00:00:00Z}\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := VerifiedBeforeChange(frontmatter.Read("---\n" + c.fm + "---\n").Data()); got != c.want {
				t.Errorf("VerifiedBeforeChange = %v, want %v", got, c.want)
			}
		})
	}
}
