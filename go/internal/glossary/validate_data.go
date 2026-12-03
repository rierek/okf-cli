package glossary

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
)

func init() { RegisterCheck("data", checkData) }

var (
	schemeTarget = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]+:`) // a URL or mailto:, not a path
)

// dataCheck is one run of `validate data` over the own register.
type dataCheck struct {
	env      *Env
	reg      *Register
	findings []Finding

	catalogue    string // base of the catalogue paths of reference targets; read on first use
	catalogueSet bool

	around    *Set // the registers around the own one, opened once for the checks across registers
	aroundErr error
	aroundSet bool
}

// others opens the registers around the own one on first use and gives the same set to every check
// that reads them: the own register is not read again, its notes join the report once. The error is
// the reason the set could not be opened; the checks across registers then do not run, the findings
// of the own register stand and checkData adds one error finding that names the reason.
func (d *dataCheck) others() (*Set, error) {
	if !d.aroundSet {
		d.aroundSet = true
		if d.around, d.aroundErr = openOthers(d.env.Root, d.env.Config, d.reg); d.aroundErr == nil {
			for _, n := range d.around.Notes {
				d.env.Note(n)
			}
		}
	}
	return d.around, d.aroundErr
}

// checkData is `validate data`: the faults a hand edit can make in the records of the register, one
// finding per fault. Fields and references come first record by record, then the checks that need
// the whole register: enumeration values (against their origin registers), identity, hierarchy and
// words, the last two of the own register only (hierarchy also across the available registers):
// another register may hold the same name or ID. Last come the pointers to other registers (stale
// handles, see stale).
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
	d.enums()
	d.identity()
	d.hierarchy()
	d.crossHierarchy()
	d.words()
	d.stale()
	if d.aroundErr != nil {
		d.findings = append(d.findings, Finding{Severity: SeverityError, Subject: reg.Scope,
			Message: "the other registers that this one includes could not be opened (" + d.aroundErr.Error() + "), so loops of parent links, enumeration values and outdated handles across registers were not checked",
			Fix:     "correct the cause named in brackets, then run okf glossary validate data again"})
	}
	return d.findings, nil
}

// report adds a finding about a record. problem finishes the sentence "<the record> ...", fix says
// what to do about it.
func (d *dataCheck) report(severity Severity, rec *Record, problem, fix string) {
	d.findings = append(d.findings, Finding{Severity: severity, Subject: d.label(rec), Message: d.where(rec) + " " + problem, Fix: fix})
}

func (d *dataCheck) err(rec *Record, problem, fix string) {
	d.report(SeverityError, rec, problem, fix)
}

// where names a record for a reader of a finding: what it is, its handle or ID, and the line of the
// register file that holds it.
func (d *dataCheck) where(rec *Record) string {
	return fmt.Sprintf("%s %s (%s, line %d)", d.noun(rec), d.label(rec), d.reg.File, rec.Line)
}

// noun is what a record is, in words.
func (d *dataCheck) noun(rec *Record) string {
	if rec.Kind == KindRemoved {
		return "removed entry"
	}
	return kindWords([]Kind{rec.Kind})
}

// label names an entry in a finding: its handle, or its ID when it has no name to form one.
func (d *dataCheck) label(rec *Record) string {
	if h := d.reg.HandleOf(rec); h != "" && Slug(rec.Name) != "" {
		return h
	}
	return rec.ID
}

// held lists the fields a record holds by name, from the ordered form of the record (empty core
// fields are absent) and the extension fields. The one exception is `members`: an empty list
// is a held field, read from the record as `"members": []`, and no key at all is not.
func held(rec *Record) map[string]any {
	out := map[string]any{}
	for _, f := range rec.Obj() {
		out[f.Key] = f.Value
	}
	if rec.Members != nil {
		out["members"] = rec.Members
	}
	return out
}

// record checks one record against the merged schema of its kind.
func (d *dataCheck) record(rec *Record) error {
	if !idPattern.MatchString(rec.ID) {
		d.err(rec, fmt.Sprintf("has the ID %q, which is not four hex digits", rec.ID), "change the ID to four lowercase hex digits (0-9, a-f) that no other entry uses")
	}
	fields := held(rec)
	// A faulty extension may have lost fields in the reading (a misspelled table): every field of
	// the data would then look unknown, so none is reported.
	if len(d.env.Schema.Findings) == 0 {
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			if _, ok := d.env.Schema.Field(rec.Kind, name); ok {
				continue
			}
			if slices.Contains(fieldOrder, name) {
				d.err(rec, fmt.Sprintf("has the field %s, which does not belong to a %s", name, d.noun(rec)), fmt.Sprintf("delete the field %s from the line", name))
			} else {
				d.err(rec, fmt.Sprintf("has the field %s, which the schema does not define", name), fmt.Sprintf("delete the field %s from the line, or define it in the schema extension beside the register", name))
			}
		}
	}
	for _, f := range d.env.Schema.Kinds[rec.Kind] {
		v, ok := fields[f.Name]
		switch {
		case ok && v != "": // an empty text is as good as none
			d.value(rec, f, v)
		case f.Required:
			d.err(rec, fmt.Sprintf("is missing the required field %s", f.Name), fmt.Sprintf("add a value for %s to the line", f.Name))
		}
	}
	if rec.Kind == KindTerm {
		return d.references(rec)
	}
	return nil
}

var typeNames = map[string]string{
	"id": "text", "handle": "text", "string": "text", "text": "text", "choice": "text", "pointer": "text", "enum": "text",
	"bool": "true or false", "strings": "a list of texts", "pointers": "a list of texts",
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
	case "id", "handle", "string", "text", "choice", "pointer", "enum":
		ok = isString
	case "bool":
		ok = isBool
	case "strings", "pointers":
		ok = isIDs
	}
	if !ok {
		d.err(rec, fmt.Sprintf("has the field %s with the wrong kind of value; it must be %s", f.Name, typeNames[f.Type]), fmt.Sprintf("rewrite the value of %s as %s", f.Name, typeNames[f.Type]))
		return
	}
	switch f.Type {
	case "choice":
		d.choice(rec, f, s)
	case "text":
		if n := sentences(s); f.MaxSentences > 0 && n > f.MaxSentences {
			d.report(SeverityWarning, rec, fmt.Sprintf("has a %s of %d sentences; %d at most are expected", f.Name, n, f.MaxSentences), fmt.Sprintf("shorten the %s to %d sentences or fewer", f.Name, f.MaxSentences))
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
		d.err(rec, "has the status deprecated, which the register does not have", fmt.Sprintf("set the status to one of %s, or remove the term with okf glossary remove", strings.Join(f.Values, ", ")))
	case len(f.Values) > 0 && !slices.Contains(f.Values, s):
		d.err(rec, fmt.Sprintf("has the value %q in the field %s, which is not allowed", s, f.Name), fmt.Sprintf("set %s to one of %s", f.Name, strings.Join(f.Values, ", ")))
	}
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
		d.err(rec, fmt.Sprintf("has the field %s pointing to %s, which is a %s, not one of the kinds it may point to (%s)", f.Name, id, kindWords([]Kind{live[0].Kind}), strings.Join(f.TargetKind, " or ")),
			fmt.Sprintf("point %s to an entry of the allowed kind", f.Name))
	case removed:
		d.err(rec, fmt.Sprintf("has the field %s pointing to %s, which was removed", f.Name, id), fmt.Sprintf("point %s to an entry that still exists, or delete the field", f.Name))
	default:
		d.err(rec, fmt.Sprintf("has the field %s pointing to %s, which no entry of this register has", f.Name, id), fmt.Sprintf("correct the ID in %s, or delete the field", f.Name))
	}
}

// references checks the type and the target of every reference of a term. A target with a scheme
// (https://, mailto:) is not checked. Any other target is a path inside the root: with a leading
// slash in the catalogue, else in the repository, which is the root.
func (d *dataCheck) references(rec *Record) error {
	field, _ := d.env.Schema.Field(KindTerm, "references")
	for i, ref := range rec.References {
		if !slices.Contains(field.Values, ref.Type) {
			d.err(rec, fmt.Sprintf("has reference %d with the type %q, which does not exist", i+1, ref.Type), "use one of the types "+strings.Join(field.Values, ", "))
		}
		if ref.Target == "" {
			d.err(rec, fmt.Sprintf("has reference %d without a target", i+1), "add the target (a URL or a file path) or delete the reference")
			continue
		}
		if schemeTarget.MatchString(ref.Target) {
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
		rel := strings.TrimPrefix(path, "/")
		if rel == "" {
			rel = "."
		}
		if !filepath.IsLocal(rel) {
			d.err(rec, fmt.Sprintf("has reference %d with the target %q, which points outside the %s", i+1, ref.Target, what), "use a path inside the "+what)
		} else if _, err := os.Stat(filepath.Join(base, rel)); err != nil {
			d.err(rec, fmt.Sprintf("has reference %d with the target %q, which does not exist in the %s", i+1, ref.Target, what), "correct the path, or delete the reference")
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
