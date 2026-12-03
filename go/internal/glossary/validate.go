package glossary

import (
	"fmt"
	"slices"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
)

// Severity of a finding: an error makes the validation fail, a warning does not.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Finding is one fault a check reports. Subject is the entry or the document it concerns (a
// handle or ID, a file path); Check is the name of the check that found it and is set by Validate.
// Message names the problem in plain words and holds the document, line and handle; Fix says what
// to do about it.
type Finding struct {
	Check    string
	Severity Severity
	Subject  string
	Message  string
	Fix      string
}

// CheckNames are the checks of `validate`, in the order they run when none is named.
var CheckNames = []string{"schema", "data", "docs"}

// Check is one validation. It reads the Env and returns its findings (Check unset); an error is a
// failure to run the check, not a finding.
type Check func(env *Env) ([]Finding, error)

var checks = map[string]Check{}

// RegisterCheck makes a check available under one of CheckNames. Each check registers itself from
// an init function of its own file; a second check under the same name, or a name outside
// CheckNames, is a programming error.
func RegisterCheck(name string, c Check) {
	if !slices.Contains(CheckNames, name) {
		panic(fmt.Sprintf("glossary: no check slot %q", name))
	}
	if _, dup := checks[name]; dup {
		panic(fmt.Sprintf("glossary: check %q registered twice", name))
	}
	checks[name] = c
}

// Env is what a check reads: the root, its loaded `.okf.toml`, the declared register and its merged
// schema. The register itself opens on first use, so a check that needs no records reads none.
type Env struct {
	Root   string
	Config map[string]any
	// Scope and File are the declared register (File relative to the root); both empty when the
	// `.okf.toml` declares none.
	Scope, File string
	Schema      *Schema
	// Notes are what the validation found worth saying but is no finding.
	Notes []string

	reg    *Register
	regErr error
}

// Note adds a note to the report.
func (e *Env) Note(message string) {
	if !slices.Contains(e.Notes, message) {
		e.Notes = append(e.Notes, message)
	}
}

// Register is the own register of the root, opened once. Its notes join the notes of the report.
func (e *Env) Register() (*Register, error) {
	if e.reg == nil && e.regErr == nil {
		e.reg, e.regErr = Open(e.Root)
		if e.regErr == nil {
			for _, n := range e.reg.Notes {
				e.Note(n)
			}
		}
	}
	return e.reg, e.regErr
}

// Report is the outcome of a validation: every finding in check order, and the notes.
type Report struct {
	Findings []Finding
	Notes    []string
}

// Count is the number of findings with this severity.
func (r *Report) Count(severity Severity) int {
	n := 0
	for _, f := range r.Findings {
		if f.Severity == severity {
			n++
		}
	}
	return n
}

// Validate runs the named checks, all of CheckNames in their order when none is named. A check
// reports its faults as findings; Validate fails only when a check cannot run, for instance on a
// malformed `[register]` table or an unreadable file.
func Validate(root string, names ...string) (*Report, error) {
	if len(names) == 0 {
		names = CheckNames
	}
	config, err := catalogue.LoadConfig(root)
	if err != nil {
		return nil, err
	}
	scope, file, ok, err := declaration(config)
	if err != nil {
		return nil, err
	}
	schema, err := LoadSchema(root, file)
	if err != nil {
		return nil, err
	}
	env := &Env{Root: root, Config: config, Scope: scope, File: file, Schema: schema}
	if !ok {
		env.Note(NoRegisterNote)
	}
	report := &Report{}
	for _, name := range names {
		check, ok := checks[name]
		if !ok {
			panic(fmt.Sprintf("glossary: check %q is not registered", name))
		}
		findings, err := check(env)
		if err != nil {
			return nil, err
		}
		for _, f := range findings {
			f.Check = name
			report.Findings = append(report.Findings, f)
		}
	}
	report.Notes = env.Notes
	return report, nil
}
