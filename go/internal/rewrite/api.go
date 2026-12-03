package rewrite

import (
	"nas/volume1/data/git/okf-tools/go/internal/diffs"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
)

// RewritePath is `okf rewrite-path <old> <new> --scan-root <scanRoot>` run in process and written:
// the literal old->new replace across the text files below scanRoot. It returns the number of files
// rewritten, the files that are not valid UTF-8 and, per bundle, the files left out because the
// bundle of layout is published or external.
func RewritePath(layout *okflink.Layout, scanRoot, old, new string) (touched int, skipped []string, readOnly []okflink.ReadOnlyCount, err error) {
	touched, plan, skipped, readOnly, err := planRewritePath(layout, scanRoot, old, new)
	if err != nil {
		return 0, nil, nil, err
	}
	if err := diffs.WritePlan(scanRoot, plan); err != nil {
		return 0, nil, nil, err
	}
	return touched, skipped, readOnly, nil
}
