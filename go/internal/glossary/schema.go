package glossary

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

// coreSchemaTOML is the core schema, the definition file shipped and versioned with the okf-cli.
//
//go:embed core-schema.toml
var coreSchemaTOML []byte

// Field is one field of a record kind: the type and the attributes the schema gives it. Ext marks
// a field of the project extension.
type Field struct {
	Name         string
	Type         string
	Required     bool
	System       bool
	Ext          bool
	Values       []string // choice, references: the allowed values
	TargetKind   []string // pointer, pointers: the kinds a pointer may target
	Scope        string   // pointer, pointers: "register" or "foreign"
	MaxSentences int      // text: more sentences give a warning
	EnumFrom     string   // enum: `<handle>#<id>` of the term whose descendants are the values
	EnumDepth    string   // enum: "children" (default) or "descendants"
	EnumStatus   []string // enum: the statuses a value may have
}

// Schema is the merged field set of a register: the core fields of every kind in the order of
// the core file, then the fields of the project extension by name. It is complete even when the
// extension is faulty: a field the extension declares badly stays in with what could be read, and
// the faults are in Findings. Data validation therefore reads the same set whether the extension
// is good or bad.
type Schema struct {
	Kinds map[Kind][]Field
	// ExtFile is the path of the extension file relative to the root; empty when the register has
	// no extension file.
	ExtFile string
	// Findings are the faults of the extension file, each an error with ExtFile as subject.
	Findings []Finding
}

// Field is the field of the kind with this name.
func (s *Schema) Field(kind Kind, name string) (Field, bool) {
	i := slices.IndexFunc(s.Kinds[kind], func(f Field) bool { return f.Name == name })
	if i < 0 {
		return Field{}, false
	}
	return s.Kinds[kind][i], true
}

// coreVersion is the version of the core schema file this build reads.
const coreVersion = 1

var (
	fieldTypes = []string{"id", "handle", "string", "text", "bool", "choice", "enum", "pointer", "pointers", "aliases", "strings", "references"}
	fieldAttrs = []string{"type", "required", "system", "values", "target_kind", "scope", "max_sentences", "enum_from", "enum_depth", "enum_status"}

	fieldName     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	referenceType = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	enumFrom      = regexp.MustCompile(`^[a-z][a-z0-9-]*\.trm\.[a-z0-9]+(?:-[a-z0-9]+)*#[0-9a-f]{4}$`)
)

// coreDef is the parsed core schema file: the fields of each kind in file order, and the handle
// prefix of the kinds that have a handle.
type coreDef struct {
	Fields map[Kind][]Field
	Prefix map[Kind]string
}

// core is the parsed core schema; the embedded file is part of the build, so a fault in it is a
// programming error and panics (the package test loads it).
var core = sync.OnceValue(func() coreDef {
	var file struct {
		Version int `toml:"version"`
		Kinds   map[string]struct {
			Prefix string         `toml:"prefix"`
			Fields map[string]any `toml:"fields"`
		} `toml:"kinds"`
	}
	md, err := toml.Decode(string(coreSchemaTOML), &file)
	if err != nil {
		panic("glossary: core-schema.toml: " + err.Error())
	}
	if file.Version != coreVersion {
		panic(fmt.Sprintf("glossary: core-schema.toml is version %d, this build reads version %d", file.Version, coreVersion))
	}
	def := coreDef{Fields: map[Kind][]Field{}, Prefix: map[Kind]string{}}
	for _, key := range md.Keys() { // fields in file order: kinds.<kind>.fields.<name>
		if len(key) != 4 || key[0] != "kinds" || key[2] != "fields" {
			continue
		}
		f, problems := parseField(key[3], file.Kinds[key[1]].Fields[key[3]], nil)
		if len(problems) > 0 {
			panic(fmt.Sprintf("glossary: core-schema.toml %s.%s: %s", key[1], key[3], strings.Join(problems, "; ")))
		}
		def.Fields[Kind(key[1])] = append(def.Fields[Kind(key[1])], f)
	}
	for _, kind := range kinds {
		if len(def.Fields[kind]) == 0 {
			panic("glossary: core-schema.toml has no kind " + string(kind))
		}
		if p := file.Kinds[string(kind)].Prefix; p != "" {
			def.Prefix[kind] = p
		}
	}
	return def
})

// CoreSchema is the core schema alone, without any extension.
func CoreSchema() *Schema { return newSchema() }

func newSchema() *Schema {
	s := &Schema{Kinds: map[Kind][]Field{}}
	for kind, fields := range core().Fields {
		s.Kinds[kind] = slices.Clone(fields)
	}
	return s
}

// ExtensionFile is the extension file of a register file: the same path with `.schema.toml`
// for the extension. The name is fixed; no setting names it.
func ExtensionFile(registerFile string) string {
	return strings.TrimSuffix(registerFile, filepath.Ext(registerFile)) + ".schema.toml"
}

// LoadSchema merges the core schema with the extension file beside the register file (relative to
// the root; empty when no register is declared, which has no extension). A missing extension file
// is no fault. A file that is not valid TOML is one finding and adds no field. Only a read error
// is an error.
func LoadSchema(root, registerFile string) (*Schema, error) {
	s := newSchema()
	if registerFile == "" {
		return s, nil
	}
	rel := ExtensionFile(registerFile)
	data, err := os.ReadFile(filepath.Join(root, rel))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	s.ExtFile = rel
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		s.fault("", "not valid TOML: %v", err)
		return s, nil
	}
	for _, key := range slices.Sorted(maps.Keys(raw)) {
		switch key {
		case "term", "collection":
			s.addKind(Kind(key), raw[key])
		case "references":
			s.addReferenceTypes(raw[key])
		default:
			s.fault(key, "unknown table; an extension holds [term.fields], [collection.fields] and [references]")
		}
	}
	return s, nil
}

// fault records an error of the extension file; where names the table or field it concerns.
func (s *Schema) fault(where, format string, a ...any) {
	message := fmt.Sprintf(format, a...)
	if where != "" {
		message = where + ": " + message
	}
	s.Findings = append(s.Findings, Finding{Severity: SeverityError, Subject: s.ExtFile, Message: message})
}

// addKind reads the table `[<kind>.fields]` of the extension.
func (s *Schema) addKind(kind Kind, table any) {
	t, ok := table.(map[string]any)
	if !ok {
		s.fault(string(kind), "must be a table with [%s.fields]", kind)
		return
	}
	for _, key := range slices.Sorted(maps.Keys(t)) {
		if key != "fields" {
			s.fault(string(kind)+"."+key, "unknown key; an extension holds only [%s.fields]", kind)
		}
	}
	raw, present := t["fields"]
	fields, ok := raw.(map[string]any)
	if !ok {
		if present {
			s.fault(string(kind)+".fields", "must be a table of fields")
		} else {
			s.fault(string(kind), "needs a [%s.fields] table", kind)
		}
		return
	}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		where := string(kind) + "." + name
		if owner, clash := coreOwner(kind, name); clash {
			if owner == kind {
				s.fault(where, "redefines a core field; an extension only adds fields, never redefines, renames or removes one")
			} else {
				s.fault(where, "is the name of a core field of %s; an extension only adds fields", owner)
			}
			continue
		}
		if !fieldName.MatchString(name) {
			s.fault(where, "field names are lowercase letters, digits and underscores, starting with a letter")
		}
		f, problems := parseField(name, fields[name], s.statuses())
		if f.System {
			problems = append(problems, "attribute \"system\" is for core fields: the CLI maintains them")
		}
		if slices.Contains([]string{"id", "handle", "aliases", "references"}, f.Type) {
			problems = append(problems, "types id, handle, aliases and references are for core fields")
		}
		for _, p := range problems {
			s.fault(where, "%s", p)
		}
		f.Ext = true
		s.Kinds[kind] = append(s.Kinds[kind], f)
	}
}

// statuses are the allowed values of the status field of a term.
func (s *Schema) statuses() []string {
	f, _ := s.Field(KindTerm, "status")
	return f.Values
}

// coreOwner finds the kind that has a core field of this name; the own kind first.
func coreOwner(kind Kind, name string) (Kind, bool) {
	for _, k := range append([]Kind{kind}, kinds...) {
		if slices.ContainsFunc(core().Fields[k], func(f Field) bool { return f.Name == name }) {
			return k, true
		}
	}
	return "", false
}

// addReferenceTypes reads `[references] types = [...]`: reference types added to the core set.
func (s *Schema) addReferenceTypes(table any) {
	var types []string
	t, _ := table.(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(t)) {
		if key != "types" {
			s.fault("references."+key, "unknown key; an extension holds only [references] types")
		}
	}
	types, _ = stringList(t["types"])
	if len(types) == 0 {
		s.fault("references", `needs types = ["name", ...]`)
		return
	}
	i := slices.IndexFunc(s.Kinds[KindTerm], func(f Field) bool { return f.Type == "references" })
	coreTypes := slices.Clone(s.Kinds[KindTerm][i].Values)
	for _, t := range types {
		switch {
		case !referenceType.MatchString(t):
			s.fault("references", "type %q: lowercase letters, digits and hyphens, starting with a letter", t)
		case slices.Contains(coreTypes, t):
			s.fault("references", "type %q is a core type", t)
		case slices.Contains(s.Kinds[KindTerm][i].Values, t):
			s.fault("references", "type %q is listed twice", t)
		default:
			s.Kinds[KindTerm][i].Values = append(s.Kinds[KindTerm][i].Values, t)
		}
	}
}

// stringList reads a TOML array of strings; ok is false for any other value.
func stringList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(list))
	for i, item := range list {
		if out[i], ok = item.(string); !ok {
			return nil, false
		}
	}
	return out, true
}

// parseField reads one field definition, an inline table of attributes. It returns what it could
// read and the faults of the definition, each a short message. statuses are the values an enum
// field may filter by.
func parseField(name string, raw any, statuses []string) (Field, []string) {
	f := Field{Name: name}
	m, ok := raw.(map[string]any)
	if !ok {
		return f, []string{"a field is an inline table such as { type = \"string\" }"}
	}
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	for _, key := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(fieldAttrs, key) {
			bad("unknown attribute %q", key)
		}
	}
	text := func(key string) string {
		v, present := m[key]
		s, isString := v.(string)
		if present && !isString {
			bad("attribute %q must be a string", key)
		}
		return s
	}
	flag := func(key string) bool {
		v, present := m[key]
		b, isBool := v.(bool)
		if present && !isBool {
			bad("attribute %q must be true or false", key)
		}
		return b
	}
	list := func(key string) []string {
		v, present := m[key]
		if !present {
			return nil
		}
		l, isList := stringList(v)
		if !isList {
			bad("attribute %q must be a list of strings", key)
		}
		return l
	}
	f.Type, f.Required, f.System = text("type"), flag("required"), flag("system")
	f.Values, f.TargetKind, f.Scope = list("values"), list("target_kind"), text("scope")
	f.EnumFrom, f.EnumDepth, f.EnumStatus = text("enum_from"), text("enum_depth"), list("enum_status")
	if v, present := m["max_sentences"]; present {
		if n, isInt := v.(int64); isInt && n > 0 {
			f.MaxSentences = int(n)
		} else {
			bad("attribute \"max_sentences\" must be a positive integer")
		}
	}

	if !slices.Contains(fieldTypes, f.Type) {
		bad("unknown type %q (types: %s)", f.Type, strings.Join(fieldTypes, ", "))
	}
	if (f.Type == "choice" || f.Type == "references") && len(f.Values) == 0 {
		bad("%s fields need values", f.Type)
	}
	if f.Type == "pointer" || f.Type == "pointers" {
		if len(f.TargetKind) == 0 {
			bad("pointer fields declare target_kind, a non-empty list of kinds")
		}
		for _, k := range f.TargetKind {
			if !slices.Contains(kinds[:len(kinds)-1], Kind(k)) { // a tombstone is no target
				bad("target_kind %q is no kind of record (kinds: term, collection, termref, colref)", k)
			}
		}
		if f.Scope == "" {
			bad("pointer fields declare scope: register (an ID of this register) or foreign (handle#id)")
		}
	} else {
		if len(f.TargetKind) > 0 {
			bad("target_kind belongs to pointer fields")
		}
		if f.Scope != "" {
			bad("scope belongs to pointer fields")
		}
	}
	if !slices.Contains([]string{"", "register", "foreign"}, f.Scope) {
		bad("scope must be register or foreign")
	}
	if f.Type == "enum" {
		if !enumFrom.MatchString(f.EnumFrom) {
			bad("enum fields need enum_from = \"<handle>#<id>\" of a term")
		}
		if !slices.Contains([]string{"", "children", "descendants"}, f.EnumDepth) {
			bad("enum_depth must be children or descendants")
		}
		for _, st := range f.EnumStatus {
			if !slices.Contains(statuses, st) {
				bad("enum_status %q is no status (%s)", st, strings.Join(statuses, ", "))
			}
		}
	}
	return f, problems
}
