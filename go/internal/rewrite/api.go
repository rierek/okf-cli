package rewrite

import "nas/volume1/data/git/okf-tools/go/internal/diffs"

// RewritePath is `okf rewrite-path <old> <new> --scan-root <scanRoot>` run in process and written:
// the literal old->new replace across the text files below scanRoot. It returns the number of files
// rewritten and the files that are not valid UTF-8.
func RewritePath(scanRoot, old, new string) (touched int, skipped []string, err error) {
	touched, plan, skipped, err := planRewritePath(scanRoot, old, new)
	if err != nil {
		return 0, nil, err
	}
	if err := diffs.WritePlan(scanRoot, plan); err != nil {
		return 0, nil, err
	}
	return touched, skipped, nil
}
