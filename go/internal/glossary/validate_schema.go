package glossary

import "slices"

func init() { RegisterCheck("schema", checkSchema) }

// obsoleteKeys are the keys of the `[glossary]` table of the `.okf.toml` of releases before the
// register: Markdown sources, the global flag and the scope table. The register is declared by
// `[register]`, and these keys have no effect.
var obsoleteKeys = []string{"sources", "global", "scopes"}

// checkSchema is `validate schema`: the faults of the extension file beside the register, and the
// obsolete keys of the `.okf.toml`. The core schema is shipped with the build and not checked here.
func checkSchema(e *Env) ([]Finding, error) {
	findings := slices.Clone(e.Schema.Findings)
	table, _ := e.Config["glossary"].(map[string]any)
	for _, key := range obsoleteKeys {
		if _, ok := table[key]; ok {
			findings = append(findings, Finding{
				Severity: SeverityWarning,
				Subject:  ".okf.toml",
				Message:  "glossary." + key + ": obsolete key, no longer read; the register is declared by [register]; remove it",
			})
		}
	}
	return findings, nil
}
