package adopt

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Values that need YAML quoting come back unchanged when the block is read.
func TestFrontmatterQuotesWhatNeedsQuoting(t *testing.T) {
	typ, by := "Run: book", "human:a,b"
	out, _, ok := withFrontmatter("# T\n", "x.md", typ, by, "2026-12-02T10:00:00Z")
	if !ok {
		t.Fatal("no frontmatter written")
	}
	block := strings.TrimPrefix(out, "---\n")
	block = block[:strings.Index(block, "---\n")]
	var got struct {
		Type, Title, Description string
		Generated                struct{ By, At string }
	}
	if err := yaml.Unmarshal([]byte(block), &got); err != nil {
		t.Fatalf("block does not parse: %v\n%s", err, block)
	}
	if got.Type != typ || got.Generated.By != by {
		t.Errorf("type %q, by %q; want %q and %q\n%s", got.Type, got.Generated.By, typ, by, block)
	}
	for _, s := range []string{`Say "hi": now`, "Step # one: [go]"} {
		out, _, _ := withFrontmatter("# "+s+"\n\n"+s+". More.\n", "x.md", "Note", "agent/1", "2026-12-02T10:00:00Z")
		var back struct{ Title, Description string }
		b := strings.TrimPrefix(out, "---\n")
		if err := yaml.Unmarshal([]byte(b[:strings.Index(b, "---\n")]), &back); err != nil || back.Title != s || back.Description != s+"." {
			t.Errorf("title and description %q came back as %q and %q (%v)\n%s", s, back.Title, back.Description, err, out)
		}
	}
}
