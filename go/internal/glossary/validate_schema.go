package glossary

import (
	"maps"
	"slices"
)

func init() { RegisterCheck("schema", checkSchema) }

// obsoleteKeys are the keys of a `[glossary.scopes.<name>]` table of the `.okf.toml` of releases
// before the register: the Markdown sources and the global flag. The register is declared by
// `[register]`, and these keys have no effect.
var obsoleteKeys = []string{"sources", "global"}

// checkSchema is `validate schema`: the faults of the extension file beside the register, and the
// obsolete keys of the `.okf.toml`. The core schema is shipped with the build and not checked here.
func checkSchema(e *Env) ([]Finding, error) {
	findings := slices.Clone(e.Schema.Findings)
	glossary, _ := e.Config["glossary"].(map[string]any)
	scopes, _ := glossary["scopes"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(scopes)) {
		table, _ := scopes[name].(map[string]any)
		for _, key := range obsoleteKeys {
			if _, ok := table[key]; ok {
				findings = append(findings, Finding{
					Severity: SeverityWarning,
					Subject:  ".okf.toml",
					Message:  ".okf.toml still has the old setting glossary.scopes." + name + "." + key + ", which is no longer read",
					Fix:      "delete that line; the register is declared by the [register] table",
				})
			}
		}
	}
	return findings, nil
}
