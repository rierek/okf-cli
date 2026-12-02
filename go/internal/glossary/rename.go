package glossary

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/diffs"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

// RenamePlan is the plan of `rename` (R12): the register change, and the files of the own root
// that carry the old handle: the schema extension and the documents with a block marker. Apply
// writes all of them in one step.
type RenamePlan struct {
	*Plan
	ID, OldHandle, NewHandle string
	// Files are the extension file and the documents that change, as edits of their text.
	Files []*DocEdit
}

// PlanRename plans giving a term or a collection of the register a new name (R12, D48, D50): the
// name and, from the slug, the handle change, the ID never. Every `handle#id` that points to the
// entry through a field of the schema extension (the ID decides, so a stale handle is healed too),
// every such pointer in the extension file (`enum_from`) and every block marker of a Markdown
// document of the root that holds the old handle gets the new handle. No alias or avoid entry
// keeps the old name. A name that another term holds as name, alias or avoid entry, or that gives
// the slug of another collection, is refused and names that entry (D78, D84, D101).
func (r *Register) PlanRename(root, query, name string, check DependentCheck) (*RenamePlan, error) {
	rp := &RenamePlan{Plan: r.newPlan("rename")}
	p := rp.Plan
	if len(p.Refusals) > 0 {
		return rp, nil
	}
	old, problem := r.pick("term", query, []Kind{KindTerm, KindCollection})
	if problem != "" {
		p.refuse(problem, "")
		return rp, nil
	}
	renamed := *old
	renamed.Name = p.normName(name)
	renamed.Handle = r.HandleOf(&renamed)
	rp.ID, rp.OldHandle, rp.NewHandle = old.ID, r.HandleOf(old), renamed.Handle
	p.refuseTakenName(old, &renamed)
	if len(p.Refusals) > 0 {
		return rp, nil
	}

	for i := range r.Records {
		rec := &r.Records[i]
		if rec == old {
			rec = &renamed
		}
		updated := r.repointed(rec, old, renamed.Handle)
		if rec == &renamed || updated.JSON() != rec.JSON() {
			p.Changes = append(p.Changes, Change{Op: OpReplace, ID: rec.ID, Entry: &updated, at: r.Records[i].Line})
		}
	}
	if err := rp.planFiles(root, old); err != nil {
		return nil, err
	}
	p.check(check)
	return rp, nil
}

// refuseTakenName refuses the new name of an entry that is the one it has; of a term that another
// term holds (D101: name, alias, avoid entry, compared case-blind and by slug); of a collection
// whose slug another collection or collection reference holds.
func (p *Plan) refuseTakenName(old, renamed *Record) {
	if renamed.Name == old.Name {
		term := p.reg.HandleOf(old) + "#" + old.ID
		p.refuse(fmt.Sprintf("name %q: %s already has this name", renamed.Name, term), term)
		return
	}
	if old.Kind == KindTerm {
		p.wordRefusals(renamed, func(w word) bool { return w.kind == "name" })
		return
	}
	for i := range p.reg.Records {
		other := &p.reg.Records[i]
		if (other.Kind == KindCollection || other.Kind == KindColRef) && other.ID != old.ID && Slug(other.Name) == Slug(renamed.Name) {
			term := p.reg.HandleOf(other) + "#" + other.ID
			p.refuse(fmt.Sprintf("name %q is taken: collection %q of %s", renamed.Name, other.Name, term), term)
		}
	}
}

// repointed is rec with every `handle#id` of an extension pointer field that points to target
// holding the new handle. The extra fields are copied before the first change, so the register
// as read stays as it was.
func (r *Register) repointed(rec, target *Record, handle string) Record {
	out := *rec
	cloned := false
	for _, f := range r.schema().Kinds[rec.Kind] {
		v, ok := rec.Extra[f.Name]
		if !ok || !f.Ext || (f.Type != "pointer" && f.Type != "pointers") {
			continue
		}
		var nv any
		changed := false
		switch val := v.(type) {
		case string:
			s := r.repoint(val, target.ID, handle)
			nv, changed = s, s != val
		case []any:
			items := slices.Clone(val)
			for i, item := range items {
				if s, ok := item.(string); ok {
					items[i] = r.repoint(s, target.ID, handle)
					changed = changed || items[i] != item
				}
			}
			nv = items
		}
		if !changed {
			continue
		}
		if !cloned {
			out.Extra, cloned = maps.Clone(rec.Extra), true
		}
		out.Extra[f.Name] = nv
	}
	return out
}

// repoint is a pointer `handle#id` of this register to the entry with this ID, now with the new
// handle: the ID decides, so a stale handle is healed too. Any other value stays.
func (r *Register) repoint(value, id, handle string) string {
	if m := pointer.FindStringSubmatch(value); m != nil && m[1] == r.Scope && m[2] == id {
		return handle + "#" + id
	}
	return value
}

// planFiles plans the files of the root that hold the entry's handle: the schema extension
// (`enum_from` and any other `handle#id` of the entry) and the Markdown documents whose block
// markers hold the old handle, fenced markers left alone as the scan leaves them.
func (rp *RenamePlan) planFiles(root string, old *Record) error {
	r := rp.Plan.reg
	if r.Schema != nil && r.Schema.ExtFile != "" {
		text, ok, err := catalogue.ReadFileVerbatim(catalogue.Join(root, r.Schema.ExtFile))
		if err != nil {
			return err
		}
		if ok { // a file that is no UTF-8 is no valid TOML: validate schema reports it
			pointers := regexp.MustCompile(`(?m)(^|[^A-Za-z0-9._-])` + regexp.QuoteMeta(r.Scope) + `\.` + core().Prefix[old.Kind] + `\.[a-z0-9-]*#` + old.ID + `\b`)
			if updated := pointers.ReplaceAllString(text, "${1}"+rp.NewHandle+"#"+old.ID); updated != text {
				rp.Files = append(rp.Files, &DocEdit{Path: r.Schema.ExtFile, Old: text, New: updated})
			}
		}
	}
	docs, err := marked(root)
	if err != nil {
		return err
	}
	olds := []string{rp.OldHandle, old.Handle} // the handle as derived and as stored
	for _, doc := range docs {
		blocks, _ := ScanBlocks(doc.text)
		text := doc.text
		var reports []BlockReport
		for _, b := range slices.Backward(blocks) { // offsets stay valid from the last block to the first
			if slices.Contains(olds, b.Handle) && b.Handle != rp.NewHandle {
				text = b.WithHandle(text, rp.NewHandle)
				reports = append(reports, BlockReport{Line: b.Line, Handle: rp.NewHandle, Status: BlockUpdated})
			}
		}
		if len(reports) > 0 {
			slices.Reverse(reports)
			rp.Files = append(rp.Files, &DocEdit{Path: doc.rel, Old: doc.text, New: text, Blocks: reports})
		}
	}
	return nil
}

// Apply writes the register and every changed file in one write plan: each is checked against the
// text the plan was made from first, and nothing is written when one has changed (drift).
func (rp *RenamePlan) Apply(root string) error {
	if rp.Refused() {
		return okferr.New(okferr.InvalidInput, rp.RefusalText())
	}
	if err := rp.Plan.drift(root); err != nil {
		return err
	}
	files, err := docEntries(root, rp.Files)
	if err != nil {
		return err
	}
	if err := diffs.WritePlan(root, append([]diffs.PlanEntry{rp.Plan.Entry()}, files...)); err != nil {
		return err
	}
	rp.Applied = true
	return nil
}

// Diff is the unified diff of the register and of every changed file.
func (rp *RenamePlan) Diff() string {
	var out strings.Builder
	out.WriteString(rp.Plan.Diff())
	for _, e := range rp.Files {
		out.WriteString(e.Diff())
	}
	return out.String()
}

// Obj is the JSON form of the plan: that of the register plan, the ID, the old and the new
// handle, and the paths of the files the rename changes besides the register.
func (rp *RenamePlan) Obj() pyjson.Obj {
	o := rp.Plan.Obj()
	files := make([]string, len(rp.Files))
	for i, e := range rp.Files {
		files[i] = e.Path
	}
	if rp.ID != "" {
		o.Set("id", rp.ID)
		o.Set("old_handle", rp.OldHandle)
		o.Set("new_handle", rp.NewHandle)
	}
	o.Set("files", files)
	return o
}
