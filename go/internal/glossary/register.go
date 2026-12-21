package glossary

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/okferr"
)

var (
	scopePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	umlauts      = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")
	nonSlug      = regexp.MustCompile(`[^a-z0-9]+`)
)

// NoRegisterNote is the note of a root that declares no register: no `[register]` table, or one
// without scope and file (a KC root holds only `copies`).
const NoRegisterNote = "no register declared: the .okf.toml of the root declares no scope and file in [register]"

// Register is the own register of a root: its records sorted by ID. Declared is set when the root
// declares it (its file may not exist yet). Notes tell what the read found worth saying (file
// missing); the core prints none. A root without a declaration has the note NoRegisterNote on the
// register it opens; OpenAll drops it at a KC root, which needs no register of its own. File is the
// register file relative to the root (empty when none is declared) and Data its bytes as read
// (nil when the file does not exist yet): a write plan edits these lines and no others.
type Register struct {
	Scope    string
	Schema   *Schema // the core schema and the extension beside the register file; nil means the core alone
	Declared bool
	File     string
	Data     []byte
	Records  []Record
	Path     string // absolute file a foreign register was read from; empty for the own register
	Notes    []string
}

// Declaration reads the `[register]` table of the root's `.okf.toml`: the scope and the file
// (relative to the root). ok is false when the root declares no register; a malformed table is an
// error. It reads no register file.
func Declaration(root string) (scope, file string, ok bool, err error) {
	config, err := catalogue.LoadConfig(root)
	if err != nil {
		return "", "", false, err
	}
	return declaration(config)
}

// declaration is Declaration on the loaded `.okf.toml`.
func declaration(config map[string]any) (scope, file string, ok bool, err error) {
	table, _ := config["register"].(map[string]any)
	if table == nil {
		return "", "", false, nil
	}
	if _, kc := copiesTable(config); kc && table["scope"] == nil && table["file"] == nil && table["include"] == nil {
		return "", "", false, nil // a KC root that holds copies and keeps no register of its own
	}
	scope, _ = table["scope"].(string)
	file, _ = table["file"].(string)
	if !scopePattern.MatchString(scope) {
		return "", "", false, okferr.Newf(okferr.InvalidInput, "[register] scope %q: lowercase letters, digits and hyphens, starting with a letter", scope)
	}
	if file == "" || !filepath.IsLocal(file) {
		return "", "", false, okferr.Newf(okferr.InvalidInput, "[register] file %q: a path inside the root is required", file)
	}
	return scope, file, true, nil
}

// Open reads the own register of the root, as declared (see Declaration). No table, or no file
// yet, gives an empty register and a note; a malformed table or record is an error.
func Open(root string) (*Register, error) {
	config, err := catalogue.LoadConfig(root)
	if err != nil {
		return nil, err
	}
	return openDeclared(root, config)
}

// openDeclared is Open on the loaded `.okf.toml`.
func openDeclared(root string, config map[string]any) (*Register, error) {
	scope, file, ok, err := declaration(config)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &Register{Notes: []string{NoRegisterNote}}, nil
	}
	schema, err := LoadSchema(root, file)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, file))
	if errors.Is(err, fs.ErrNotExist) {
		return &Register{Scope: scope, Declared: true, File: file, Schema: schema, Notes: []string{"register file " + file + " does not exist yet"}}, nil
	}
	if err != nil {
		return nil, err
	}
	reg, err := Read(scope, data)
	if err != nil {
		return nil, okferr.Newf(okferr.InvalidInput, "%s: %v", file, err)
	}
	reg.Declared = true
	reg.File = file
	reg.Schema = schema
	return reg, nil
}

// Read parses register data: one record per line, blank lines skipped. The records come out sorted
// by ID, equal IDs in file order. A repeated ID is no error here, so that validation can report
// it; a line that is no record of a known kind is.
func Read(scope string, data []byte) (*Register, error) {
	reg := &Register{Scope: scope, Data: data}
	for n, line := range bytes.Split(data, []byte("\n")) {
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		rec, err := parseRecord(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n+1, err)
		}
		rec.Line, rec.Scope = n+1, scope
		reg.Records = append(reg.Records, rec)
	}
	slices.SortStableFunc(reg.Records, func(a, b Record) int { return strings.Compare(a.ID, b.ID) })
	return reg, nil
}

// ByID returns every record with the ID: one in a valid register, several when the file holds the
// ID twice.
func (r *Register) ByID(id string) []*Record {
	i, found := slices.BinarySearchFunc(r.Records, id, func(rec Record, id string) int { return strings.Compare(rec.ID, id) })
	var out []*Record
	for ; found && i < len(r.Records) && r.Records[i].ID == id; i++ {
		out = append(out, &r.Records[i])
	}
	return out
}

// Slug is the readable part of a handle: lowercase, umlauts spelled out (ä to ae, ß to ss), accents
// dropped, every other run of non-alphanumerics one hyphen.
func Slug(name string) string {
	ascii := make([]byte, 0, len(name))
	for _, b := range []byte(norm.NFKD.String(umlauts.Replace(strings.ToLower(name)))) {
		if b < 0x80 {
			ascii = append(ascii, b)
		}
	}
	return strings.Trim(nonSlug.ReplaceAllString(string(ascii), "-"), "-")
}

// Handle forms the handle `<scope>.<prefix>.<slug>` of an entry with this name; the prefix is the
// one the core schema gives the kind (`trm` for a term, `col` for a collection). It is empty for a
// kind that has no name: a term reference or a tombstone.
func Handle(scope string, kind Kind, name string) string {
	prefix := core().Prefix[kind]
	if prefix == "" {
		return ""
	}
	return scope + "." + prefix + "." + Slug(name)
}

// HandleOf is the handle of a record of this register: the scope of the register, never the one a
// stored handle may carry, and the slug of the name.
func (r *Register) HandleOf(rec *Record) string { return Handle(r.Scope, rec.Kind, rec.Name) }

// Pointer shows what an in-register pointer (a parent or member ID) points at: the handle of a
// term, collection or collection reference, the `handle#id` target of a term reference. ok is
// false when the register holds no such entry.
func (r *Register) Pointer(id string) (shown string, ok bool) {
	for _, rec := range r.ByID(id) {
		switch rec.Kind {
		case KindTermRef:
			return rec.Target, true
		case KindTerm, KindCollection, KindColRef:
			return r.HandleOf(rec), true
		}
	}
	return "", false
}
