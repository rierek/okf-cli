package frontmatter

import "testing"

func TestReadDelimiterLines(t *testing.T) {
	for _, c := range []struct {
		name, text, block, body string
		unclosed                bool
	}{
		{"exact lines", "---\nk: v\n---\nbody", "\nk: v\n", "\nbody", false},
		{"CR allowed", "---\r\nk: v\r\n---\r\nbody", "\r\nk: v\r\n", "\r\nbody", false},
		{"empty block", "---\n---\n", "\n", "\n", false},
		{"closing at EOF without newline", "---\nk: v\n---", "\nk: v\n", "", false},
		{"opening with trailing characters", "---x\nk: v\n---\n", "", "---x\nk: v\n---\n", false},
		{"opening with trailing space", "--- \nk: v\n---\n", "", "--- \nk: v\n---\n", false},
		{"longer line does not close", "---\nk: v\n----\nj: w\n--- note\n---\nbody", "\nk: v\n----\nj: w\n--- note\n", "\nbody", false},
		{"unclosed", "---\nk: v\n---x\n", "", "---\nk: v\n---x\n", true},
		{"opening only", "---", "", "---", true},
		{"no opening", "k: v\n---\n", "", "k: v\n---\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Read(c.text)
			if d.Block != c.block || d.Body != c.body || d.Unclosed != c.unclosed || d.Head+d.Body != c.text {
				t.Errorf("Read(%q) = block %q body %q unclosed %v head %q", c.text, d.Block, d.Body, d.Unclosed, d.Head)
			}
		})
	}
}
