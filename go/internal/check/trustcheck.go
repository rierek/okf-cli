package check

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// The trust, lifecycle and format rules (§5.2-§5.5, §7): what a concept says of its own provenance,
// and whether the actors and timestamps it names read as the spec defines them. Every one is a
// warning but the stale information; a value that does not read is ignored by the consumers, not an
// error of the file. The values are read as the spec's own validator reads them, through the one
// parsers of package spec.

// labelled is a frontmatter value with the label the messages name it by.
type labelled struct {
	label string
	value *yaml.Node
}

// verifiedEvents are the `verified` events that have a non-empty `by` and `at` (§5.2), with their
// labels `verified[i]`; the others are the Trust rule's findings and no event for anything else.
func verifiedEvents(fm *yaml.Node) (events []*yaml.Node, labels []string) {
	for i, e := range spec.AsList(frontmatter.Lookup(fm, "verified")) {
		if frontmatter.IsMap(e) && !spec.Absent(frontmatter.Lookup(e, "by")) && !spec.Absent(frontmatter.Lookup(e, "at")) {
			events = append(events, e)
			labels = append(labels, fmt.Sprintf("verified[%d]", i))
		}
	}
	return events, labels
}

// generatedOf is the `generated` mapping when it has a non-empty `by`, else nil.
func generatedOf(fm *yaml.Node) *yaml.Node {
	g := frontmatter.Lookup(fm, "generated")
	if frontmatter.IsMap(g) && !spec.Absent(frontmatter.Lookup(g, "by")) {
		return g
	}
	return nil
}

// sourceEntries are the `sources` entries that are mappings with a non-empty `resource` (§5.1), with
// their labels `sources[i]`; the shape rules report the rest.
func sourceEntries(fm *yaml.Node) (entries []*yaml.Node, labels []string) {
	for i, e := range spec.AsList(frontmatter.Lookup(fm, "sources")) {
		if frontmatter.IsMap(e) && !spec.Absent(frontmatter.Lookup(e, "resource")) {
			entries = append(entries, e)
			labels = append(labels, fmt.Sprintf("sources[%d]", i))
		}
	}
	return entries, labels
}

// windowMoments are the `from` and `to` of a usage window that is a mapping with both.
func windowMoments(label string, window *yaml.Node) []labelled {
	if !frontmatter.IsMap(window) || spec.Absent(frontmatter.Lookup(window, "from")) || spec.Absent(frontmatter.Lookup(window, "to")) {
		return nil
	}
	return []labelled{{label + ".from", frontmatter.Lookup(window, "from")}, {label + ".to", frontmatter.Lookup(window, "to")}}
}

// actorFields are `generated.by`, every `verified[].by` of an event and every `sources[].author`.
func actorFields(fm *yaml.Node) []labelled {
	var out []labelled
	if g := generatedOf(fm); g != nil {
		out = append(out, labelled{"generated.by", frontmatter.Lookup(g, "by")})
	}
	events, labels := verifiedEvents(fm)
	for i, e := range events {
		out = append(out, labelled{labels[i] + ".by", frontmatter.Lookup(e, "by")})
	}
	entries, labels := sourceEntries(fm)
	for i, e := range entries {
		if author := frontmatter.Lookup(e, "author"); !spec.Absent(author) {
			out = append(out, labelled{labels[i] + ".author", author})
		}
	}
	return out
}

// timestampFields are every timestamp-valued key that says something: `generated.at` of a generated
// with a `by`, `verified[].at` of an event, `sources[].last_modified`, the `from` and `to` of a usage
// window and `stale_after`.
func timestampFields(fm *yaml.Node) []labelled {
	var out []labelled
	if g := generatedOf(fm); g != nil {
		if at := frontmatter.Lookup(g, "at"); !spec.Absent(at) {
			out = append(out, labelled{"generated.at", at})
		}
	}
	events, labels := verifiedEvents(fm)
	for i, e := range events {
		out = append(out, labelled{labels[i] + ".at", frontmatter.Lookup(e, "at")})
	}
	out = append(out, windowMoments("usage_window", frontmatter.Lookup(fm, "usage_window"))...)
	entries, labels := sourceEntries(fm)
	for i, e := range entries {
		if lm := frontmatter.Lookup(e, "last_modified"); !spec.Absent(lm) {
			out = append(out, labelled{labels[i] + ".last_modified", lm})
		}
		out = append(out, windowMoments(labels[i]+".usage_window", frontmatter.Lookup(e, "usage_window"))...)
	}
	if sa := frontmatter.Lookup(fm, "stale_after"); !spec.Absent(sa) {
		out = append(out, labelled{"stale_after", sa})
	}
	return out
}

// checkGenerated (§5.2): `generated` is a mapping with a non-empty `by`.
func checkGenerated(c *fileCtx) []string {
	if g := frontmatter.Lookup(c.fm, "generated"); spec.Absent(g) || generatedOf(c.fm) != nil {
		return nil
	}
	return []string{"`generated` is a mapping with a `by` field"}
}

// checkVerified (§5.2): every `verified` entry is a mapping with a non-empty `by` and `at`; the
// consumers ignore an entry that is not.
func checkVerified(c *fileCtx) []string {
	var out []string
	for i, e := range spec.AsList(frontmatter.Lookup(c.fm, "verified")) {
		if !frontmatter.IsMap(e) || spec.Absent(frontmatter.Lookup(e, "by")) || spec.Absent(frontmatter.Lookup(e, "at")) {
			out = append(out, fmt.Sprintf("`verified[%d]` needs `by` and `at`; consumers ignore it", i))
		}
	}
	return out
}

// checkStatus (§5.4): a set `status` is draft, stable or deprecated; an absent one is stable.
func checkStatus(c *fileCtx) []string {
	value := frontmatter.Lookup(c.fm, "status")
	if spec.Absent(value) || (isPyStr(value) && slices.Contains(statuses, frontmatter.ScalarText(value))) {
		return nil
	}
	return []string{fmt.Sprintf("`status` is %s, not draft, stable or deprecated; consumers treat it as not current",
		pytext.ReprStr(frontmatter.ScalarText(value)))}
}

// checkSupersededBy (§5.4): `superseded_by` has a meaning only with `status: deprecated`.
func checkSupersededBy(c *fileCtx) []string {
	if spec.Absent(frontmatter.Lookup(c.fm, "superseded_by")) {
		return nil
	}
	status := frontmatter.Lookup(c.fm, "status")
	if isPyStr(status) && frontmatter.ScalarText(status) == "deprecated" {
		return nil
	}
	return []string{"`superseded_by` has a meaning only with `status: deprecated`"}
}

// checkStaleAfter (§5.5): information that a `stale_after` has passed the run's clock. A value that
// does not parse is a Format finding.
func checkStaleAfter(c *fileCtx) []string {
	if spec.Staleness(c.fm, c.run.now) != spec.Stale {
		return nil
	}
	return []string{fmt.Sprintf("the concept is stale: `stale_after` %s has passed", frontmatter.ScalarText(frontmatter.Lookup(c.fm, "stale_after")))}
}

// valueText is the text a value prints as in a message.
func valueText(n *yaml.Node) string { return pytext.ReprStr(frontmatter.ScalarText(n)) }

// checkActor (§7): `generated.by`, `verified[].by` and `sources[].author` are actors:
// `<producer>/<version>` or `<scheme>:<id>`.
func checkActor(c *fileCtx) []string {
	var out []string
	for _, p := range actorFields(c.fm) {
		if _, _, ok := spec.ParseActor(p.value); !ok {
			out = append(out, fmt.Sprintf("`%s` is no actor, which is `<producer>/<version>` or `<scheme>:<id>` such as `human:<id>`; found %s",
				p.label, valueText(p.value)))
		}
	}
	return out
}

// checkTimestamp (§5): every timestamp-valued key is an RFC 3339 date-time with an offset, or a date.
func checkTimestamp(c *fileCtx) []string {
	var out []string
	for _, p := range timestampFields(c.fm) {
		if _, ok := spec.ParseTimestamp(p.value); !ok {
			msg := "`%s` is no RFC 3339 date-time with an offset, such as 2026-06-30T14:00:00Z, or a date such as 2026-06-30; found %s"
			if p.label == "stale_after" {
				msg = "`%s` does not parse, so consumers never treat the concept as fresh: it is an RFC 3339 date-time with an offset or a date; found %s"
			}
			out = append(out, fmt.Sprintf(msg, p.label, valueText(p.value)))
		}
	}
	return out
}

// checkDateOnly (§5): `generated.at` and `verified[].at` are date-times; consumers compare them with
// each other, and a date reads as 00:00 UTC.
func checkDateOnly(c *fileCtx) []string {
	var out []string
	for _, p := range timestampFields(c.fm) {
		if (p.label == "generated.at" || strings.HasSuffix(p.label, "].at")) && spec.IsDateOnly(p.value) {
			out = append(out, fmt.Sprintf("write `%s` as a date-time, because consumers compare it with the other of generated.at and verified[].at", p.label))
		}
	}
	return out
}

// checkTrustCurrent (§5.3): information that no `verified` event is current, which makes the concept
// unverified.
func checkTrustCurrent(c *fileCtx) []string {
	g := generatedOf(c.fm)
	if g == nil {
		return nil
	}
	generatedAt, ok := spec.ParseTimestamp(frontmatter.Lookup(g, "at"))
	if !ok {
		return nil
	}
	events, _ := verifiedEvents(c.fm)
	n := 0
	for _, e := range events {
		at, ok := spec.ParseTimestamp(frontmatter.Lookup(e, "at"))
		if !ok {
			continue
		}
		if !at.Before(generatedAt) {
			return nil
		}
		n++
	}
	if n == 0 {
		return nil
	}
	return []string{"no verification is current: each `verified` event is older than `generated.at`, so consumers read the concept as unverified"}
}
