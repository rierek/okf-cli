package glossary

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
)

// The marker pair of a glossary block (D55): the opening marker holds the collection handle and
// nothing else, each marker sits on a line of its own.
const (
	blockOpenFormat = "<!-- okf:glossary %s -->"
	blockClose      = "<!-- /okf:glossary -->"
)

// MarkerPair is the empty marker pair of a block for the collection with this handle, one marker
// per line: what an author places in a document so that `update` fills the block.
func MarkerPair(handle string) string {
	return fmt.Sprintf(blockOpenFormat, handle) + "\n" + blockClose + "\n"
}

var (
	blockOpenRE  = regexp.MustCompile(`^ {0,3}<!--[ \t]+okf:glossary[ \t]+(\S+)[ \t]+-->[ \t]*$`)
	blockCloseRE = regexp.MustCompile(`^ {0,3}<!--[ \t]+/okf:glossary[ \t]+-->[ \t]*$`)
	// the loose forms catch a hand-damaged marker that the exact forms miss, so it is reported
	// instead of vanishing from every scan
	blockOpenLoose  = regexp.MustCompile(`^ {0,3}<!--[ \t]*okf:glossary(?:\s|-|$)`)
	blockCloseLoose = regexp.MustCompile(`^ {0,3}<!--[ \t]*/okf:glossary(?:\s|-|$)`)
)

// Block is one glossary block of a document: the opening marker line, the content, the closing
// marker line. Offsets are byte offsets into the text that was scanned, so a caller splices with
// them directly; when it splices several blocks it works from the last to the first.
type Block struct {
	Handle string
	Line   int // 1-based line of the opening marker
	// HandleStart and HandleEnd bound the handle inside the opening marker line.
	HandleStart, HandleEnd int
	// Body is the start of the content (the line after the opening marker), Close the start of the
	// closing marker line: text[Body:Close] is the content, line endings included.
	Body, Close int
	EOL         string // line ending of the opening marker line, "\n" or "\r\n"
}

// Content is the current content of the block in the text that was scanned.
func (b Block) Content(text string) string { return text[b.Body:b.Close] }

// WithHandle is the text with the handle of the block's opening marker replaced and every other
// byte unchanged.
func (b Block) WithHandle(text, handle string) string {
	return text[:b.HandleStart] + handle + text[b.HandleEnd:]
}

// BlockProblem is a marker that makes no block: a marker line that is none of the two forms, a
// closing marker without an opening one, an opening marker without a closing one. The text of such
// a marker is never touched. Plain says what is wrong in words for a reader who does not know the
// register (Line is not set for a marker that names no collection); Fix says what to do. `update`
// shows Plain, `validate docs` both.
type BlockProblem struct {
	Line  int
	Plain string
	Fix   string
}

// exampleOpenMarker is an opening marker with a handle as an example for fix texts.
var exampleOpenMarker = fmt.Sprintf(blockOpenFormat, "demo.col.basics")

const exampleHandleHint = ", with the name of the collection in place of demo.col.basics"

// ScanBlocks lists the glossary blocks of a document in order, and the markers that make none.
// A marker inside a fenced code block is example text and counts for nothing (D55).
func ScanBlocks(text string) ([]Block, []BlockProblem) {
	lines := strings.SplitAfter(text, "\n")
	if n := len(lines); lines[n-1] == "" {
		lines = lines[:n-1]
	}
	fenced := make([]bool, len(lines))
	for _, span := range catalogue.FenceLineSpans(lines) {
		for i := span.First; i < span.End; i++ {
			fenced[i] = true
		}
	}
	var blocks []Block
	var problems []BlockProblem
	var open *Block
	unclosed := func() {
		problems = append(problems, BlockProblem{Line: open.Line, Plain: fmt.Sprintf("the glossary block %s is never closed", open.Handle),
			Fix: "add the end marker " + blockClose + " below the block"})
		open = nil
	}
	offset := 0
	for i, raw := range lines {
		start := offset
		offset += len(raw)
		if fenced[i] {
			continue
		}
		eol := lineEnding(raw)
		line := strings.TrimSuffix(raw, eol)
		switch {
		case blockOpenRE.MatchString(line):
			if open != nil {
				unclosed()
			}
			m := blockOpenRE.FindStringSubmatchIndex(line)
			open = &Block{Handle: line[m[2]:m[3]], Line: i + 1, HandleStart: start + m[2], HandleEnd: start + m[3], Body: offset, EOL: eol}
		case blockCloseRE.MatchString(line):
			if open == nil {
				problems = append(problems, BlockProblem{Line: i + 1, Plain: "the end marker of a glossary block has no start marker before it",
					Fix: "delete the line, or add the start marker " + exampleOpenMarker + " above the block" + exampleHandleHint})
				continue
			}
			open.Close = start
			blocks = append(blocks, *open)
			open = nil
		case blockOpenLoose.MatchString(line):
			problems = append(problems, BlockProblem{Line: i + 1, Plain: "this line looks like the start marker of a glossary block but is written wrongly",
				Fix: "write it exactly as " + exampleOpenMarker + exampleHandleHint})
		case blockCloseLoose.MatchString(line):
			problems = append(problems, BlockProblem{Line: i + 1, Plain: "this line looks like the end marker of a glossary block but is written wrongly",
				Fix: "write it exactly as " + blockClose})
		}
	}
	if open != nil {
		unclosed()
	}
	slices.SortStableFunc(problems, func(a, b BlockProblem) int { return a.Line - b.Line })
	return blocks, problems
}

// lineEnding is the line ending a line carries: "\r\n", "\n", or "" for the last line of a text
// without a final newline.
func lineEnding(line string) string {
	switch {
	case strings.HasSuffix(line, "\r\n"):
		return "\r\n"
	case strings.HasSuffix(line, "\n"):
		return "\n"
	}
	return ""
}

// docEOL is the line ending of a document: that of its first line, "\n" for none.
func docEOL(text string) string {
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

// insertBlock is the text with a block appended: after a blank line, in the line ending of the
// document. Every byte of the text stays; only a missing final newline is added to its last line.
func insertBlock(text, handle, content string) (newText string, line int) {
	eol := docEOL(text)
	gap := ""
	switch {
	case text == "":
	case !strings.HasSuffix(text, "\n"):
		gap = eol + eol
	case !strings.HasSuffix(text, eol+eol):
		gap = eol
	}
	block := fmt.Sprintf(blockOpenFormat, handle) + eol + strings.ReplaceAll(content, "\n", eol) + blockClose + eol
	return text + gap + block, strings.Count(text+gap, "\n") + 1
}
