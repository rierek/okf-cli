package frontmatter

import (
	"slices"
	"testing"
)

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

func TestTags(t *testing.T) {
	for _, c := range []struct {
		name, fm string
		want     []string
	}{
		{"scalar is one tag", "tags: a, b\n", []string{"a, b"}},
		{"scalar is stripped", "tags: '  a  '\n", []string{"a"}},
		{"flow list", "tags: [a, b]\n", []string{"a", "b"}},
		{"block list", "tags:\n  - a\n  - b\n", []string{"a", "b"}},
		{"list drops empty items", "tags: [a, '', ' ']\n", []string{"a"}},
		{"absent", "type: X\n", []string{}},
		{"null", "tags:\n", []string{}},
		{"explicit null", "tags: null\n", []string{}},
		{"empty string", "tags: ''\n", []string{}},
		{"empty list", "tags: []\n", []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Tags(Read("---\n" + c.fm + "---\n").Data()); !slices.Equal(got, c.want) {
				t.Errorf("Tags = %q, want %q", got, c.want)
			}
		})
	}
}

func TestReadReportsDuplicateKey(t *testing.T) {
	for _, c := range []struct{ name, fm, key string }{
		{"top level", "a: 1\nb: 2\na: 3\n", "a"},
		{"nested", "m:\n  k: 1\n  k: 2\n", "k"},
		{"no duplicate", "a: 1\nb: 2\n", ""},
		{"merge key may repeat", "<<: {a: 1}\n<<: {b: 2}\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Read("---\n" + c.fm + "---\n")
			if d.DuplicateKey != c.key {
				t.Errorf("DuplicateKey = %q, want %q", d.DuplicateKey, c.key)
			}
			if (c.key != "") != (d.Err != "" && d.Root == nil) {
				t.Errorf("Err = %q, Root nil = %v", d.Err, d.Root == nil)
			}
		})
	}
	if d := Read("---\na: [\n---\n"); d.DuplicateKey != "" || d.Err == "" {
		t.Errorf("a syntax error is no duplicate key: %+v", d)
	}
}

func TestTagTypesYAML11BooleansLikePyYAML(t *testing.T) {
	root := Read("---\na: yes\nb: No\nc: ON\nd: off\ne: 'yes'\nf: y\ng: n\nh: !!str on\ni: true\nj: yesterday\nk: yEs\nl: oFF\nm: Yes\n---\n").Data()
	for key, want := range map[string]string{
		"a": "!!bool", "b": "!!bool", "c": "!!bool", "d": "!!bool", "e": "!!str", "f": "!!str", "g": "!!str",
		"h": "!!str", "i": "!!bool", "j": "!!str", "k": "!!str", "l": "!!str", "m": "!!bool",
	} {
		if got := Tag(Lookup(root, key)); got != want {
			t.Errorf("Tag(%s) = %s, want %s", key, got, want)
		}
	}
}
