package glossary

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
)

func init() { RegisterCheck("data", checkData) }

var (
	sentenceEnd = regexp.MustCompile(`[.!?](?:\s|$)`)
	urlTarget   = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://`)
)

// dataCheck is one run of `validate data` over the own register.
type dataCheck struct {
	env      *Env
	reg      *Register
	findings []Finding

	catalogue    string // base of the catalogue paths of reference targets; read on first use
	catalogueSet bool
}

// checkData is `validate data`: the faults a hand edit can make in the records of the register, one
// finding per fault. Fields and references come first record by record, then the checks that need
// the whole register: identity, hierarchy and words. Checks across registers are not made here.
func checkData(e *Env) ([]Finding, error) {
	reg, err := e.Register()
	if err != nil {
		return nil, err
	}
	d := &dataCheck{env: e, reg: reg}
	if len(e.Schema.Findings) > 0 {
		e.Note("the extension file " + e.Schema.ExtFile + " has faults (see validate schema): fields of the register that no schema defines are not reported")
	}
	for i := range reg.Records {
		if err := d.record(&reg.Records[i]); err != nil {
			return nil, err
		}
	}
	d.identity()
	d.hierarchy()
	d.words()
	return d.findings, nil
}

func (d *dataCheck) report(severity Severity, rec *Record, format string, a ...any) {
	d.findings = append(d.findings, Finding{Severity: severity, Subject: d.label(rec), Message: fmt.Sprintf(format, a...)})
}

func (d *dataCheck) err(rec *Record, format string, a ...any) {
	d.report(SeverityError, rec, format, a...)
}

// label names an entry in a finding: its handle, or its ID when it has no name to form one.
func (d *dataCheck) label(rec *Record) string {
	if h := d.reg.HandleOf(rec); h != "" && Slug(rec.Name) != "" {
		return h
	}
	return rec.ID
}

// held lists the fields a record holds by name: the core fields with a value (a stored record
// omits an empty one, so an empty value counts as absent) and the extension fields. A core value
// is a string, a bool or a list.
func held(rec *Record) map[string]any {
	out := map[string]any{}
	rv := reflect.ValueOf(rec).Elem()
	for i := range rv.NumField() {
		name, _, _ := strings.Cut(rv.Type().Field(i).Tag.Get("json"), ",")
		if name == "" || name == "-" || rv.Field(i).IsZero() {
			continue
		}
		if rv.Field(i).Kind() == reflect.String {
			out[name] = rv.Field(i).String() // Kind is a string type
		} else {
			out[name] = rv.Field(i).Interface()
		}
	}
	maps.Copy(out, rec.Extra)
	return out
}

func isList(fieldType string) bool {
	return slices.Contains([]string{"strings", "pointers", "aliases", "references"}, fieldType)
}

// record checks one record against the merged schema of its kind.
func (d *dataCheck) record(rec *Record) error {
	if !idPattern.MatchString(rec.ID) {
		d.err(rec, "ID %q is not four hex digits", rec.ID)
	}
	fields := held(rec)
	// A faulty extension may have lost fields in the reading (a misspelled table): every field of
	// the data would then look unknown, so none is reported.
	if len(d.env.Schema.Findings) == 0 {
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			if _, ok := d.env.Schema.Field(rec.Kind, name); ok {
				continue
			}
			if slices.Contains(coreFields, name) {
				d.err(rec, "%s: not a field of a %s", name, rec.Kind)
			} else {
				d.err(rec, "%s: unknown field, neither in the core schema nor in the extension", name)
			}
		}
	}
	for _, f := range d.env.Schema.Kinds[rec.Kind] {
		v, ok := fields[f.Name]
		switch {
		case ok:
			d.value(rec, f, v)
		case f.Required && !isList(f.Type): // an empty list is stored as no key
			d.err(rec, "%s: required field is missing", f.Name)
		}
	}
	if rec.Kind == KindTerm {
		return d.references(rec)
	}
	return nil
}

var typeNames = map[string]string{
	"id": "a string", "handle": "a string", "string": "a string", "text": "a string", "choice": "a string", "pointer": "a string",
	"bool": "true or false", "strings": "a list of strings", "pointers": "a list of strings",
}

// value checks the value of one field by the type the schema gives it. Enumerations, aliases and
// references are checked where their meaning is: enumerations against the origin register, the
// other two in the references check and by the reader.
func (d *dataCheck) value(rec *Record, f Field, v any) {
	ids, isIDs := v.([]string)
	if list, ok := v.([]any); ok { // the extension fields come as decoded JSON
		isIDs = true
		for _, item := range list {
			s, ok := item.(string)
			isIDs = isIDs && ok
			ids = append(ids, s)
		}
	}
	s, isString := v.(string)
	_, isBool := v.(bool)
	ok := true
	switch f.Type {
	case "id", "handle", "string", "text", "choice", "pointer":
		ok = isString
	case "bool":
		ok = isBool
	case "strings", "pointers":
		ok = isIDs
	}
	if !ok {
		d.err(rec, "%s: must be %s", f.Name, typeNames[f.Type])
		return
	}
	switch f.Type {
	case "choice":
		d.choice(rec, f, s)
	case "text":
		if n := sentences(s); f.MaxSentences > 0 && n > f.MaxSentences {
			d.report(SeverityWarning, rec, "%s: %d sentences, more than %d", f.Name, n, f.MaxSentences)
		}
	case "pointer":
		d.pointer(rec, f, s)
	case "pointers":
		for _, id := range ids {
			d.pointer(rec, f, id)
		}
	}
}

func (d *dataCheck) choice(rec *Record, f Field, s string) {
	switch {
	case f.Name == "status" && s == "deprecated":
		d.err(rec, "status: deprecated does not exist; remove the entry or keep it approved (allowed: %s)", strings.Join(f.Values, ", "))
	case len(f.Values) > 0 && !slices.Contains(f.Values, s):
		d.err(rec, "%s: %q is not one of %s", f.Name, s, strings.Join(f.Values, ", "))
	}
}

// sentences counts the sentences of a text: a full stop, question or exclamation mark before a
// space or the end ends one. ponytail: an abbreviation such as "e.g. " counts as an end; a smarter
// split if real summaries trip over it.
func sentences(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	n := len(sentenceEnd.FindAllStringIndex(text, -1))
	if !strings.ContainsAny(text[len(text)-1:], ".!?") {
		n++
	}
	return n
}

// pointer checks the target of an in-register pointer. A pointer across registers
// (`handle#id`) is not resolved here.
func (d *dataCheck) pointer(rec *Record, f Field, id string) {
	if f.Scope != "register" || len(f.TargetKind) == 0 {
		return
	}
	var live []*Record
	removed := false
	for _, target := range d.reg.ByID(id) {
		if target.Kind == KindRemoved {
			removed = true
		} else {
			live = append(live, target)
		}
	}
	switch {
	case slices.ContainsFunc(live, func(t *Record) bool { return slices.Contains(f.TargetKind, string(t.Kind)) }):
	case len(live) > 0:
		d.err(rec, "%s: %s points to a %s; allowed: %s", f.Name, id, live[0].Kind, strings.Join(f.TargetKind, ", "))
	case removed:
		d.err(rec, "%s: %s points to a removed entry", f.Name, id)
	default:
		d.err(rec, "%s: %s points to no entry of the register", f.Name, id)
	}
}

// references checks the type and the target of every reference of a term. A URL target is not
// checked. Any other target is a path: with a leading slash in the catalogue, else in the
// repository, which is the root.
func (d *dataCheck) references(rec *Record) error {
	field, _ := d.env.Schema.Field(KindTerm, "references")
	for i, ref := range rec.References {
		where := fmt.Sprintf("references[%d]", i+1)
		if !slices.Contains(field.Values, ref.Type) {
			d.err(rec, "%s: unknown type %q (types: %s)", where, ref.Type, strings.Join(field.Values, ", "))
		}
		if ref.Target == "" {
			d.err(rec, "%s: no target", where)
			continue
		}
		if urlTarget.MatchString(ref.Target) {
			continue
		}
		path, _, _ := strings.Cut(ref.Target, "#")
		base, what := d.env.Root, "repository"
		if strings.HasPrefix(path, "/") {
			var err error
			if base, err = d.catalogueRoot(); err != nil {
				return err
			}
			if base == "" {
				d.env.Note("references: no catalogue known (the root has no [published] table and the user config no root): catalogue paths are not checked")
				continue
			}
			what = "catalogue"
		}
		if _, err := os.Stat(filepath.Join(base, path)); err != nil {
			d.err(rec, "%s: target %q does not exist in the %s", where, ref.Target, what)
		}
	}
	return nil
}

// catalogueRoot is the base of catalogue paths: the root itself when it is a catalogue (it
// declares `[published]`), else the `root` of the user config; "" when neither exists.
func (d *dataCheck) catalogueRoot() (string, error) {
	if !d.catalogueSet {
		d.catalogueSet = true
		if _, published := d.env.Config["published"]; published {
			d.catalogue = d.env.Root
			return d.catalogue, nil
		}
		var err error
		if d.catalogue, err = catalogue.ConfiguredRoot(); err != nil {
			return "", err
		}
	}
	return d.catalogue, nil
}
