package okflink

import "nas/volume1/data/git/okf-tools/go/internal/okferr"

// RefuseWrite is the refusal of a write run whose explicit target abs lies in a published or
// external bundle: nil when abs may be written. A published copy is rewritten from its source and
// an external bundle belongs to its own repository, so a change made here is lost or misplaced.
// The message names the bundle and the reason like the refusal of reindex.
func (l *Layout) RefuseWrite(abs string) error { return l.RefuseWriteVia(abs, nil) }

// RefuseWriteVia is RefuseWrite whose message, for a published copy, tells the command to run at
// the source: command gets the source path and abs relative to the bundle root (`.` for the root).
// Without command the message says to make the change at the source.
func (l *Layout) RefuseWriteVia(abs string, command func(source, sub string) string) error {
	r, ro := l.ReadOnly(abs)
	if !ro {
		return nil
	}
	if r.Source == "" {
		return okferr.Newf(okferr.InvalidInput, "refusing to write into %s: external bundle (.okf.toml external)", r.Bundle)
	}
	if command == nil {
		return okferr.Newf(okferr.InvalidInput, "refusing to write into %s: %s; make the change at the source, %s", r.Bundle, r, r.Source)
	}
	sub := l.RelIn(r, abs)
	if sub == "" {
		sub = "."
	}
	return okferr.Newf(okferr.InvalidInput, "refusing to write into %s: %s; run `%s` there", r.Bundle, r, command(r.Source, sub))
}
