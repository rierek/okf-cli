package glossary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

const (
	openMark  = "<!-- okf:glossary demo.col.entrances -->"
	closeMark = "<!-- /okf:glossary -->"
	// the content of the block of demo.col.entrances: Gate, Door and Latch
	entrances = "- **Door** — An opening.\n- **Gate** — A checkpoint.\n- **Latch** — A fastener | closes.\n"
)

func TestScanBlocksFindsHandleOffsetsAndIgnoresFences(t *testing.T) {
	text := "Intro\n" + openMark + "\nold\n" + closeMark + "\n```md\n" + openMark + "\nexample\n" + closeMark + "\n```\n<!-- okf:glossary demo.col.nothing -->\n<!-- /okf:glossary -->"
	blocks, problems := ScanBlocks(text)
	if len(problems) != 0 || len(blocks) != 2 {
		t.Fatalf("blocks %+v, problems %+v: the fenced pair is no block", blocks, problems)
	}
	b := blocks[0]
	if b.Handle != "demo.col.entrances" || b.Line != 2 || b.Content(text) != "old\n" || text[b.HandleStart:b.HandleEnd] != b.Handle {
		t.Errorf("block %+v", b)
	}
	if got := b.WithHandle(text, "demo.col.renamed"); got != strings.Replace(text, "demo.col.entrances", "demo.col.renamed", 1) {
		t.Errorf("only the handle of the marker changes:\n%s", got)
	}
	if blocks[1].Content(text) != "" || blocks[1].Line != 10 {
		t.Errorf("the empty block at the end of the text without newline: %+v", blocks[1])
	}
}

func TestScanBlocksTakesNoMarkerOfAnIndentedCodeBlock(t *testing.T) {
	text := "   " + openMark + "\nthree spaces\n   " + closeMark + "\n    " + openMark + "\n    code\n    " + closeMark + "\n"
	blocks, problems := ScanBlocks(text)
	if len(blocks) != 1 || blocks[0].Line != 1 || len(problems) != 0 {
		t.Errorf("blocks %+v, problems %+v: four spaces make an indented code block, not a marker", blocks, problems)
	}
}

func TestScanBlocksReportsMarkersThatMakeNoBlock(t *testing.T) {
	text := openMark + "\nno end\n" + openMark + "\n" + closeMark + "\n" + closeMark + "\n<!-- okf:glossary collection=demo.col.x#1c01 hash=0123 -->\n"
	blocks, problems := ScanBlocks(text)
	var lines []int
	for _, p := range problems {
		lines = append(lines, p.Line)
	}
	if len(blocks) != 1 || blocks[0].Line != 3 || !slices.Equal(lines, []int{1, 5, 6}) {
		t.Errorf("blocks %+v, problem lines %v: the first block is unclosed, the third closeMark has no openMark, the last marker is no handle", blocks, lines)
	}
}

func TestUpdateRestoresABlockAndLeavesEveryOtherByte(t *testing.T) {
	s := shelfSet(t)
	table := "<!-- okf:glossary demo.col.parts -->"
	hand := "Before **bold** <!-- not ours -->\n\n" + openMark + "\n- **Gate** — hand edited\n" + closeMark + "\n\nMiddle\n\n" + table + "\n| Term |\n" + closeMark + "\n\nAfter"
	got, reports := s.updateText(hand)
	parts := s.Render(s.Own.ByID("1c03")[0]).Text
	want := "Before **bold** <!-- not ours -->\n\n" + openMark + "\n" + entrances + closeMark + "\n\nMiddle\n\n" + table + "\n" + parts + closeMark + "\n\nAfter"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if len(reports) != 2 || reports[0].Status != BlockUpdated || reports[1].Status != BlockUpdated || reports[1].Line != 9 {
		t.Errorf("reports %+v", reports)
	}
	if again, reports := s.updateText(got); again != got || reports[0].Status != BlockUnchanged {
		t.Errorf("a second update changes nothing: %+v", reports)
	}
}

func TestUpdateKeepsCRLFAndFencedMarkers(t *testing.T) {
	s := shelfSet(t)
	fence := "```md\r\n" + openMark + "\r\nexample\r\n" + closeMark + "\r\n```\r\n"
	text := "# Doc\r\n\r\n" + openMark + "\r\nstale\r\n" + closeMark + "\r\n" + fence
	got, _ := s.updateText(text)
	want := "# Doc\r\n\r\n" + openMark + "\r\n" + strings.ReplaceAll(entrances, "\n", "\r\n") + closeMark + "\r\n" + fence
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if strings.Count(got, "\n") != strings.Count(got, "\r\n") {
		t.Error("a bare LF came into a CRLF document")
	}
}

func TestUpdateReportsAnUnresolvableMarkerAndStillRefreshesTheOthers(t *testing.T) {
	s := shelfSet(t)
	text := "<!-- okf:glossary demo.col.nope -->\nstale\n" + closeMark + "\n<!-- okf:glossary demo.trm.gate -->\nx\n" + closeMark + "\n" + openMark + "\nstale\n" + closeMark + "\n"
	got, reports := s.updateText(text)
	if !strings.HasPrefix(got, "<!-- okf:glossary demo.col.nope -->\nstale\n"+closeMark+"\n<!-- okf:glossary demo.trm.gate -->\nx\n"+closeMark+"\n") ||
		!strings.Contains(got, openMark+"\n"+entrances+closeMark) {
		t.Errorf("both unusable blocks stay, the good one is refreshed:\n%s", got)
	}
	var status []string
	for _, r := range reports {
		status = append(status, r.Status)
	}
	if !slices.Equal(status, []string{BlockError, BlockError, BlockUpdated}) || !strings.Contains(reports[1].Message, "names a term, but a block shows a collection") {
		t.Errorf("reports %+v", reports)
	}
}

func TestUpdateSkipsABlockThatNeedsARegisterTheHostLacks(t *testing.T) {
	own, err := Read("demo", []byte(shelf+`{"id": "2e01", "kind": "termref", "target": "gone.trm.shared#9d01", "reach": "term"}
{"id": "1c05", "kind": "collection", "name": "Far", "summary": "F.", "members": ["2e01", "0a04"], "form": "list"}
`))
	if err != nil {
		t.Fatal(err)
	}
	text := "<!-- okf:glossary demo.col.far -->\nkept\n" + closeMark + "\n"
	got, reports := (&Set{Own: own}).updateText(text)
	if got != text || len(reports) != 1 || reports[0].Status != BlockSkipped || !strings.Contains(reports[0].Message, "register 'gone'") {
		t.Errorf("the block stays as written, got %q, %+v", got, reports)
	}
}

func TestInsertAppendsAfterABlankLineAndKeepsEveryByteBefore(t *testing.T) {
	for _, text := range []string{"# Doc\n\nText.\n", "# Doc\n\nText.\n\n", "# Doc\n\nNo newline at the end", ""} {
		got, line := insertBlock(text, "demo.col.entrances", entrances)
		if !strings.HasPrefix(got, text) {
			t.Errorf("the text before the block changed: %q", got)
		}
		block := got[strings.Index(got, openMark):]
		if block != openMark+"\n"+entrances+closeMark+"\n" || strings.Split(got, "\n")[line-1] != openMark {
			t.Errorf("%q: block %q at line %d", text, block, line)
		}
	}
	two, _ := insertBlock("a\n", "demo.col.entrances", entrances)
	two, _ = insertBlock(two, "demo.col.parts", "x\n")
	if blocks, problems := ScanBlocks(two); len(blocks) != 2 || len(problems) != 0 || strings.Contains(strings.Split(two, closeMark)[1], "demo.col.entrances") {
		t.Errorf("a second insert adds a second block: %q", two)
	}
	if crlf, _ := insertBlock("a\r\nb\r\n", "demo.col.entrances", entrances); strings.Count(crlf, "\n") != strings.Count(crlf, "\r\n") {
		t.Errorf("a CRLF document gets CRLF lines: %q", crlf)
	}
}

func TestApplyDocsRefusesADocumentThatChangedSincePlanned(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.md", openMark+"\nstale\n"+closeMark+"\n")
	write("b.md", openMark+"\nstale\n"+closeMark+"\n")
	edits, err := shelfSet(t).PlanUpdate(root, []string{"a.md", "b.md"})
	if err != nil || len(edits) != 2 {
		t.Fatalf("edits %v, err %v", edits, err)
	}
	write("b.md", "edited meanwhile\n")
	err = ApplyDocs(root, edits)
	if failure := okferr.As(err); failure.Kind != okferr.Drift || !strings.Contains(failure.Message, "b.md") {
		t.Fatalf("want a drift refusal naming b.md, got %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "a.md")); string(data) != openMark+"\nstale\n"+closeMark+"\n" {
		t.Error("a drift refusal writes nothing, not even the other document")
	}
}

func TestPlanUpdateWithoutPathsFindsTheMarkedDocumentsOfTheRoot(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"a.md":            openMark + "\nstale\n" + closeMark + "\n",
		"sub/b.md":        "x\n" + openMark + "\n" + closeMark + "\n",
		"plain.md":        "no block\n",
		".hidden/c.md":    openMark + "\n" + closeMark + "\n",
		"notes.txt":       openMark + "\n" + closeMark + "\n",
		"sub/binary.md":   "\xff\xfe" + openMark,
		"sub/unmarked.md": "<!-- okf:index -->\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edits, err := shelfSet(t).PlanUpdate(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, e := range edits {
		paths = append(paths, e.Path)
	}
	if !slices.Equal(paths, []string{"a.md", "sub/b.md"}) {
		t.Errorf("documents %v", paths)
	}
	if _, err := shelfSet(t).PlanUpdate(root, []string{"../outside.md"}); okferr.As(err).Kind != okferr.InvalidInput {
		t.Errorf("a path outside the root is refused: %v", err)
	}
	if _, err := shelfSet(t).PlanUpdate(root, []string{"missing.md"}); okferr.As(err).Kind != okferr.NotFound {
		t.Errorf("a missing document is not found: %v", err)
	}
}

// The marker pair the TUI puts into the buffer is one empty block of the handle that the scan reads
// back: no problem, no content.
func TestMarkerPairIsOneEmptyBlockOfTheHandle(t *testing.T) {
	text := "text\n\n" + MarkerPair("demo.col.entrances") + "\nmore\n"
	blocks, problems := ScanBlocks(text)
	if len(problems) != 0 || len(blocks) != 1 || blocks[0].Handle != "demo.col.entrances" || blocks[0].Content(text) != "" {
		t.Fatalf("blocks = %+v, problems = %+v; want one empty block of demo.col.entrances", blocks, problems)
	}
}
