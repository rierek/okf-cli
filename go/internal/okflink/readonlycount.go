package okflink

import (
	"fmt"

	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

// ReadOnlyCount is the number of files a writer left out of its run because their bundle is read-only.
type ReadOnlyCount struct {
	Reason ReadOnlyReason
	N      int
}

// CountReadOnly adds one skipped file of the bundle in r to counts, one entry per bundle.
func CountReadOnly(counts []ReadOnlyCount, r ReadOnlyReason) []ReadOnlyCount {
	for i := range counts {
		if counts[i].Reason == r {
			counts[i].N++
			return counts
		}
	}
	return append(counts, ReadOnlyCount{r, 1})
}

// Text is the report line of one bundle.
func (c ReadOnlyCount) Text() string {
	return fmt.Sprintf("read-only      %s  (%s \u2014 %d file(s) skipped)", c.Reason.Bundle, c.Reason, c.N)
}

// ReadOnlyData is the `read_only` value of a JSON result: one row per read-only bundle.
func ReadOnlyData(counts []ReadOnlyCount) []pyjson.Obj {
	rows := make([]pyjson.Obj, len(counts))
	for i, c := range counts {
		rows[i] = pyjson.O("bundle", c.Reason.Bundle, "skipped", c.N, "reason", c.Reason.String())
	}
	return rows
}
