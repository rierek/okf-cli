// Package glossary is the pure core of the glossary register: the typed records of the JSONL
// register of a bundle, its sorted and duplicate-tolerant read, the handle rule and the lookup of
// an entry by name, alias, handle or ID. It prints nothing and knows no command line, envelope or
// terminal: everything worth telling the caller (a missing register, a discouraged name) comes
// back as notes in the result, so the CLI verbs and the TUI are adapters on the same value.
package glossary

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Kind is the type of a register record.
type Kind string

// The five record types of a register.
const (
	KindTerm       Kind = "term"
	KindCollection Kind = "collection"
	KindTermRef    Kind = "termref" // term of another register, referenced by `handle#id`
	KindColRef     Kind = "colref"  // collection of another register, referenced by `handle#id`
	KindRemoved    Kind = "removed" // tombstone: only the ID stays, and is never given out again
)

// StatusDraft is the status of a term its register has not published; a foreign draft is invisible
// in every other root (R5).
const StatusDraft = "draft"

// Alias is another name of a term, with an optional language.
type Alias struct {
	Name string `json:"name"`
	Lang string `json:"lang,omitempty"`
}

// Reference points a term to a subject document or to code.
type Reference struct {
	Type   string `json:"type"`
	Target string `json:"target"`
}

// Record is one line of a register. Which fields a record uses follows its Kind; the others stay
// zero. Handle is the stored value: the handle an entry answers to comes from Register.HandleOf.
// Extra holds the fields of the project's schema extension, whatever their value.
type Record struct {
	ID              string      `json:"id"`
	Kind            Kind        `json:"kind"`
	Handle          string      `json:"handle,omitempty"`
	Name            string      `json:"name,omitempty"`
	Aliases         []Alias     `json:"aliases,omitempty"`
	Summary         string      `json:"summary,omitempty"`
	Description     string      `json:"description,omitempty"`
	Status          string      `json:"status,omitempty"`
	Parents         []string    `json:"parents,omitempty"`
	Avoid           []string    `json:"avoid,omitempty"`
	LanguageNeutral bool        `json:"language_neutral,omitempty"`
	References      []Reference `json:"references,omitempty"`
	Form            string      `json:"form,omitempty"`
	NamesLang       string      `json:"names_lang,omitempty"`
	Members         []string    `json:"members,omitempty"`
	Target          string      `json:"target,omitempty"`
	Reach           string      `json:"reach,omitempty"`

	Extra map[string]any `json:"-"`
	// Line is the 1-based line of the record in its file.
	Line int `json:"-"`
	// Scope is the scope of the register the record was read from.
	Scope string `json:"-"`
}

// coreFields are the JSON keys the typed fields of Record take; any other key is Extra.
var coreFields = []string{"id", "kind", "handle", "name", "aliases", "summary", "description", "status",
	"parents", "avoid", "language_neutral", "references", "form", "names_lang", "members", "target", "reach"}

var kinds = []Kind{KindTerm, KindCollection, KindTermRef, KindColRef, KindRemoved}

// parseRecord decodes one register line.
func parseRecord(line []byte) (Record, error) {
	var rec Record
	if err := json.Unmarshal(line, &rec); err != nil {
		return rec, err
	}
	if rec.ID == "" {
		return rec, fmt.Errorf("record without id")
	}
	if !slices.Contains(kinds, rec.Kind) {
		return rec, fmt.Errorf("unknown kind %q", rec.Kind)
	}
	var all map[string]any
	if err := json.Unmarshal(line, &all); err != nil {
		return rec, err
	}
	for _, key := range coreFields {
		delete(all, key)
	}
	if len(all) > 0 {
		rec.Extra = all
	}
	return rec, nil
}
