package tagwrite

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
	"nas/volume1/data/git/okf-tools/go/internal/yamlpatch"
)

// pathsStep brings the path fields of a file (§6.2: `resource`, `superseded_by`, `sources[].resource`,
// the fields of an Attested Computation and, in a root index, `license`) to the form of spec 0.3
// (D68): a value that names a file of its own bundle reads `/<path from the bundle root>`, one that
// names a file of another bundle is relative to the file, and a bare value that only the legacy fallback
// finds from the bundle root gets its leading `/`. A value that is a URL or already resolves stays.
// A value that names no file of the bundle or the catalogue (a host path, a hull-relative path,
// prose) stays unchanged and is a finding of kind `not-a-bundle-path`.
func (m *migrateRun) pathsStep(f *migrateFile) ([]yamlpatch.Edit, error) {
	bundle, inBundle := m.layout.BundleOf(f.ap)
	rootIndex := inBundle && filepath.Base(f.ap) == "index.md" && filepath.Dir(f.ap) == bundle.Root
	var edits []yamlpatch.Edit
	for _, pf := range spec.PathFields(f.data, rootIndex) {
		if newRaw, ok := m.checkPathValue(f, pf.Label, pf.Value.Value); ok {
			edits = append(edits, yamlpatch.SetPath(pathSteps(pf.KeyPath), yamlpatch.Str(newRaw)))
		}
	}
	return edits, nil
}

// checkPathValue is the paths step for one value: the 0.3 form when the value only resolves through the
// legacy fallback (ok), a finding `not-a-bundle-path` when it names no file, nothing otherwise.
func (m *migrateRun) checkPathValue(f *migrateFile, label, raw string) (newRaw string, ok bool) {
	t := m.layout.Resolve(f.ap, raw, okflink.PathField)
	switch {
	case t.Kind == okflink.URL || t.Kind == okflink.Empty:
	case t.Kind == okflink.External || !t.Exists:
		m.finding(f.path, "paths", "not-a-bundle-path", label+" "+quoteValue(raw)+" names no file of the bundle or the catalogue")
	case t.Fallback != okflink.NoFallback:
		return m.layout.Link(f.ap, t.Abs, true) + t.Suffix, true
	}
	return "", false
}

// pathFieldText is whether a `sources[].resource` value counts as a path field: it is not empty and holds
// no whitespace (spec.PathFields), else it is a scope descriptor.
func pathFieldText(resource string) bool {
	return resource != "" && !strings.ContainsFunc(resource, unicode.IsSpace)
}

// pathSteps is the key path of a path field as SetPath takes it: list indexes are ints.
func pathSteps(keys []string) []any {
	steps := make([]any, len(keys))
	for i, k := range keys {
		steps[i] = k
		if n, err := strconv.Atoi(k); err == nil && i > 0 {
			steps[i] = n
		}
	}
	return steps
}

func quoteValue(s string) string { return strconv.Quote(s) }
