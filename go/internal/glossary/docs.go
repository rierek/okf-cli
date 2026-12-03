package glossary

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/diffs"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// What became of one block of a document.
const (
	BlockInserted  = "inserted"
	BlockUpdated   = "updated"
	BlockUnchanged = "unchanged"
	BlockSkipped   = "skipped" // left as it is: the host lacks a register the collection needs
	BlockError     = "error"   // left as it is: marker or collection is unusable
)

// BlockReport tells what happened to one block, or marker, of a document. Handle is empty for a
// marker that is no block.
type BlockReport struct {
	Line    int
	Handle  string
	Status  string
	Message string
}

// DocEdit is the planned change of one document: its text as read and as it becomes. Nothing is
// written until ApplyDocs.
type DocEdit struct {
	Path     string // relative to the root, with slashes
	Old, New string
	Blocks   []BlockReport
}

// Changed reports whether the edit changes the document.
func (e *DocEdit) Changed() bool { return e.Old != e.New }

// Failed reports whether a block or marker of the document was unusable.
func (e *DocEdit) Failed() bool {
	return slices.ContainsFunc(e.Blocks, func(b BlockReport) bool { return b.Status == BlockError })
}

// Entry is the edit as the write plan of the diffs package holds it.
func (e *DocEdit) Entry() diffs.PlanEntry {
	return diffs.PlanEntry{Path: e.Path, Old: &e.Old, New: &e.New}
}

// Diff is the unified diff of the edit; empty when it changes nothing.
func (e *DocEdit) Diff() string {
	var out strings.Builder
	for _, d := range diffs.UnifiedDiffs([]diffs.PlanEntry{e.Entry()}, nil) {
		out.WriteString(d.Diff)
	}
	return out.String()
}

// docEntries is the write plan of the changed edits, each checked against the document as it lies
// on disk: one that is no longer the text the edit was planned from is drift.
func docEntries(root string, edits []*DocEdit) ([]diffs.PlanEntry, error) {
	var plan []diffs.PlanEntry
	for _, e := range edits {
		if !e.Changed() {
			continue
		}
		now, err := os.ReadFile(catalogue.Join(root, e.Path))
		if err != nil {
			return nil, err
		}
		if string(now) != e.Old {
			return nil, okferr.Newf(okferr.Drift, "%s changed since the plan was made; nothing written", e.Path)
		}
		plan = append(plan, e.Entry())
	}
	return plan, nil
}

// ApplyDocs writes the changed documents through the write plan of the diffs package. It refuses
// to write anything when one of them is no longer the text the edit was planned from.
func ApplyDocs(root string, edits []*DocEdit) error {
	plan, err := docEntries(root, edits)
	if err != nil {
		return err
	}
	return diffs.WritePlan(root, plan)
}

// PlanInsert plans appending a block for a collection of the own register to a document. query
// names the collection (name, alias, handle or ID); the marker holds its handle. A block is refused
// when the host lacks a register the collection needs, as its content would be incomplete.
func (s *Set) PlanInsert(root, path, query string) (*DocEdit, error) {
	col, err := s.Own.Collection(query)
	if err != nil {
		return nil, err
	}
	doc, err := readDoc(root, path)
	if err != nil {
		return nil, err
	}
	handle := s.Own.HandleOf(col)
	rendered := s.Render(col)
	if len(rendered.Missing) > 0 {
		return nil, okferr.Newf(okferr.InvalidInput, "collection %s needs %s, not available on this host: its block would be incomplete", handle, registers(rendered.Missing))
	}
	text, line := insertBlock(doc.text, handle, rendered.Text)
	if blocks, _ := ScanBlocks(text); !slices.ContainsFunc(blocks, func(b Block) bool { return b.Line == line && b.Handle == handle }) {
		return nil, okferr.Newf(okferr.InvalidInput, "%s: the block would not be a block there: the document ends inside a fenced code block or an open marker", doc.rel)
	}
	return &DocEdit{Path: doc.rel, Old: doc.text, New: text, Blocks: []BlockReport{{Line: line, Handle: handle, Status: BlockInserted}}}, nil
}

// PlanUpdate plans regenerating every block of the given documents (paths relative to the root);
// without paths, of every document of the root that holds a marker. Documents without a block are
// left out of the plan. A block that cannot be regenerated stays as it is and is reported; the
// other blocks of its document are regenerated all the same (R30).
func (s *Set) PlanUpdate(root string, paths []string) ([]*DocEdit, error) {
	var docs []document
	var err error
	if len(paths) == 0 {
		docs, err = marked(root)
	} else {
		docs, err = readDocs(root, paths)
	}
	if err != nil {
		return nil, err
	}
	var edits []*DocEdit
	for _, doc := range docs {
		text, reports := s.updateText(doc.text)
		if len(reports) > 0 {
			edits = append(edits, &DocEdit{Path: doc.rel, Old: doc.text, New: text, Blocks: reports})
		}
	}
	return edits, nil
}

// updateText regenerates the content of every usable block of a text; marker lines and all text
// outside the markers stay byte for byte. The line ending of a block's content is that of its
// opening marker.
func (s *Set) updateText(text string) (string, []BlockReport) {
	blocks, problems := ScanBlocks(text)
	var reports []BlockReport
	for _, p := range problems {
		reports = append(reports, BlockReport{Line: p.Line, Status: BlockError, Message: p.Plain})
	}
	var out strings.Builder
	pos := 0
	for _, b := range blocks {
		ev := s.evalBlock(text, b)
		reports = append(reports, ev.BlockReport)
		if ev.Status == BlockUpdated {
			out.WriteString(text[pos:b.Body])
			out.WriteString(ev.Body)
			pos = b.Close
		}
	}
	out.WriteString(text[pos:])
	slices.SortStableFunc(reports, func(a, b BlockReport) int { return a.Line - b.Line })
	return out.String(), reports
}

// blockEval is what a block of a text is against the register: Status is error (no usable
// collection), skipped (the host lacks a register), updated (the content differs from the current
// render) or unchanged. Problem is set for error. Col, Rendered and Body (the render in the line
// ending of the block) are set for the last two.
type blockEval struct {
	BlockReport
	Problem  *BlockProblem
	Col      *Record
	Rendered Rendered
	Body     string
}

// evalBlock is the one judgement of a block that `update` and `validate docs` share.
func (s *Set) evalBlock(text string, b Block) blockEval {
	ev := blockEval{BlockReport: BlockReport{Line: b.Line, Handle: b.Handle}}
	col, problem := s.Own.markerCollection(b.Handle)
	if problem != nil {
		ev.Status, ev.Message, ev.Problem = BlockError, problem.Plain, problem
		return ev
	}
	ev.Rendered = s.Render(col)
	if len(ev.Rendered.Missing) > 0 {
		ev.Status = BlockSkipped
		ev.Message = "needs " + registers(ev.Rendered.Missing) + ", not available on this host"
		return ev
	}
	ev.Col = col
	ev.Body = strings.ReplaceAll(ev.Rendered.Text, "\n", b.EOL)
	ev.Status = BlockUnchanged
	if ev.Body != b.Content(text) {
		ev.Status = BlockUpdated
	}
	return ev
}

// markerCollection is the collection or collection reference a marker handle stands for: an entry
// of this register that the handle names (D55, D61). A problem says why there is none; its Line is
// not set.
func (r *Register) markerCollection(handle string) (*Record, *BlockProblem) {
	var hits []Hit
	for _, h := range r.Lookup(handle).Hits {
		if h.Match == MatchHandle {
			hits = append(hits, h)
		}
	}
	kind := ""
	if len(hits) == 1 {
		kind = kindWords([]Kind{hits[0].Record.Kind})
	}
	switch {
	case len(hits) == 0:
		return nil, &BlockProblem{Plain: fmt.Sprintf("the glossary block %s names no collection of the register", handle),
			Fix: "correct the name in the start marker (the name of the collection, like demo.col.basics), or add the collection to the register"}
	case len(hits) > 1:
		return nil, &BlockProblem{Plain: fmt.Sprintf("the glossary block %s matches more than one entry of the register", handle),
			Fix: "write the full name of the collection in the start marker, like demo.col.basics, so that it matches one entry"}
	case hits[0].Record.Kind != KindCollection && hits[0].Record.Kind != KindColRef:
		return nil, &BlockProblem{Plain: fmt.Sprintf("the glossary block %s names a %s, but a block shows a collection", handle, kind),
			Fix: "write the name of a collection in the start marker, like demo.col.basics"}
	}
	return hits[0].Record, nil
}

func registers(scopes []string) string {
	if len(scopes) == 1 {
		return "register '" + scopes[0] + "'"
	}
	return "registers '" + strings.Join(scopes, "', '") + "'"
}

// document is a text of the root as it lies on disk, read once.
type document struct{ rel, text string }

// readDoc reads a document named by a path relative to the root (or absolute, inside it).
func readDoc(root, path string) (document, error) {
	abs := catalogue.Join(root, path)
	rel, err := filepath.Rel(root, abs)
	if err != nil || !filepath.IsLocal(rel) {
		return document{}, okferr.Newf(okferr.InvalidInput, "%s: the document must lie inside the root", path)
	}
	if !strings.HasSuffix(rel, ".md") {
		return document{}, okferr.Newf(okferr.InvalidInput, "%s: only Markdown documents (.md) hold glossary blocks", path)
	}
	text, ok, err := catalogue.ReadFileVerbatim(abs)
	switch {
	case os.IsNotExist(err):
		return document{}, okferr.Newf(okferr.NotFound, "%s: no such document", path)
	case err != nil:
		return document{}, err
	case !ok:
		return document{}, okferr.Newf(okferr.InvalidInput, "%s: not valid UTF-8", path)
	}
	return document{filepath.ToSlash(rel), text}, nil
}

// readDocs reads the named documents, each once, in the order given.
func readDocs(root string, paths []string) ([]document, error) {
	var docs []document
	for _, path := range paths {
		doc, err := readDoc(root, path)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(docs, func(d document) bool { return d.rel == doc.rel }) {
			docs = append(docs, doc)
		}
	}
	return docs, nil
}

// inNestedCatalogue reports whether abs lies below a directory of the root, not the root itself,
// that has its own .okf.toml: that directory is another catalogue.
func inNestedCatalogue(root, abs string) bool {
	for dir := filepath.Dir(abs); dir != root && len(dir) > len(root); dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".okf.toml")); err == nil {
			return true
		}
	}
	return false
}

// marked reads every Markdown document of the root that holds the text of a glossary marker; a
// file that is not valid UTF-8 is no document of ours. A nested catalogue is not searched.
func marked(root string) ([]document, error) {
	var docs []document
	for abs := range catalogue.IterAllMd(root, false) {
		if inNestedCatalogue(root, abs) {
			continue
		}
		text, ok, err := catalogue.ReadFileVerbatim(abs)
		if err != nil {
			return nil, err
		}
		if !ok || !strings.Contains(text, "okf:glossary") {
			continue
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			return nil, err
		}
		docs = append(docs, document{filepath.ToSlash(rel), text})
	}
	return docs, nil
}
