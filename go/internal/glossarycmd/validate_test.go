package glossarycmd_test

import (
	"path/filepath"
	"testing"
)

func TestValidateGoldens(t *testing.T) {
	for _, c := range []struct {
		name string
		root string
		args []string
	}{
		{"validate-clean", "root-validate-clean", []string{"validate"}},
		{"validate-schema-bad", "root-validate-bad", []string{"validate", "schema"}},
		{"validate-schema-bad-json", "root-validate-bad", []string{"validate", "schema", "--json"}},
		{"validate-all-bad", "root-validate-bad", []string{"validate"}},
		{"validate-data-bad-extension", "root-validate-bad", []string{"validate", "data"}},
		{"validate-docs-bad-extension", "root-validate-bad", []string{"validate", "docs"}},
		{"validate-data-hand-edited", "root-validate-data", []string{"validate", "data"}},
		{"validate-data-hand-edited-json", "root-validate-data", []string{"validate", "data", "--json"}},
		{"validate-schema-hand-edited", "root-validate-data", []string{"validate", "schema"}},
		{"validate-docs", "root-validate-docs", []string{"validate", "docs"}},
		{"validate-docs-json", "root-validate-docs", []string{"validate", "docs", "--json"}},
		{"validate-warnings-only", "root-validate-warn", []string{"validate"}},
		{"validate-warnings-only-json", "root-validate-warn", []string{"validate", "--json"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			golden(t, c.name, run(t, filepath.Join("testdata", c.root), c.args...))
		})
	}
}
