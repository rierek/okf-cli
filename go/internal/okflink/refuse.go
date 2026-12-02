package okflink

import "nas/volume1/data/git/okf-tools/go/internal/okferr"

// RefuseWrite is the refusal of a write run whose explicit target abs lies in a published or
// external bundle: nil when abs may be written. A published copy is rewritten from its source and
// an external bundle belongs to its own repository, so a change made here is lost or misplaced.
// The message names the bundle and the reason like the refusal of reindex.
func (l *Layout) RefuseWrite(abs string) error {
	r, ro := l.ReadOnly(abs)
	if !ro {
		return nil
	}
	if r.Source == "" {
		return okferr.Newf(okferr.InvalidInput, "refusing to write into %s: external bundle (.okf.toml external)", r.Bundle)
	}
	return okferr.Newf(okferr.InvalidInput, "refusing to write into %s: %s; make the change in %s there", r.Bundle, r, r.Source)
}
