package linkscan

import (
	"slices"
	"testing"
)

func TestMdLinks(t *testing.T) {
	type want struct {
		target string
		image  bool
		def    bool
	}
	for _, tc := range []struct {
		name, text string
		want       []want
	}{
		{"plain", "[t](x.md)", []want{{"x.md", false, false}}},
		{"angle", "[t](<x.md>)", []want{{"x.md", false, false}}},
		{"angle with space", "[t](<my note.md> \"T\")", []want{{"my note.md", false, false}}},
		{"double-quote title", `[t](x.md "Title")`, []want{{"x.md", false, false}}},
		{"single-quote title", `[t](x.md 'Title')`, []want{{"x.md", false, false}}},
		{"paren title", `[t](x.md (Title))`, []want{{"x.md", false, false}}},
		{"blanks and empty text", "[]( x.md )", []want{{"x.md", false, false}}},
		{"nested brackets", "[a [b] c](x.md)", []want{{"x.md", false, false}}},
		{"balanced parens", "[t](a(1).md)", []want{{"a(1).md", false, false}}},
		{"link in link text deactivates the outer", "[a [b](x.md) c](y.md)", []want{{"x.md", false, false}}},
		{"link in image alt keeps the image", "![a [b](x.md) c](y.md)", []want{{"x.md", false, false}, {"y.md", true, false}}},
		{"escaped bang is a link", `\![t](x.md)`, []want{{"x.md", false, false}}},
		{"escaped backslash before bang is an image", `\\![t](x.md)`, []want{{"x.md", true, false}}},
		{"escaped opening bracket", `\[t](x.md)`, nil},
		{"escaped closing bracket", `[t\](x.md)`, nil},
		{"escaped backslash before bracket", `\\[t](x.md)`, []want{{"x.md", false, false}}},
		{"escaped parenthesis in destination", `[t](a\)b.md)`, []want{{`a\)b.md`, false, false}}},
		{"multibyte text and destination", "é [ü](<ä ö.md>) ß [id]: ñ.md", []want{{"ä ö.md", false, false}}},
		{"multibyte definition", "ü\n[id]: ñ.md \"T\"\n", []want{{"ñ.md", false, true}}},
		{"definition after paragraph text", "text\n[id]: x.md", []want{{"x.md", false, true}}},
		{"unbalanced parens", "[t](a(1.md)", nil},
		{"image", "![p](pic.png)", []want{{"pic.png", true, false}}},
		{"linked image", "[![p](pic.png)](x.md)", []want{{"pic.png", true, false}, {"x.md", false, false}}},
		{"definition", "[id]: x.md \"Title\"\n", []want{{"x.md", false, true}}},
		{"definition indented 3", "   [id]: <x.md>", []want{{"x.md", false, true}}},
		{"definition indented 4", "    [id]: x.md", nil},
		{"definition garbage after", "[id]: x.md trailing", nil},
		{"footnote", "[^1]: note text", nil},
		{"empty destination", "[t]() [t](<>)", nil},
		{"not a link", "[t] (x.md) [t]", nil},
		{"code span", "`[t](x.md)` [u](y.md)", []want{{"y.md", false, false}}},
		{"fence", "```\n[t](x.md)\n[id]: z.md\n```\n[u](y.md)", []want{{"y.md", false, false}}},
		{"indented block", "para\n\n    [t](x.md)\n\n[u](y.md)", []want{{"y.md", false, false}}},
		{"comment", "<!-- [t](x.md) -->[u](y.md)", []want{{"y.md", false, false}}},
		{"sync span", "<!-- okf:sync a -->\n[t](x.md)\n<!-- /okf:sync -->\n[u](y.md)", []want{{"y.md", false, false}}},
		{"order", "[a](1.md)\n[id]: 2.md\n[b](3.md)", []want{{"1.md", false, false}, {"2.md", false, true}, {"3.md", false, false}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []want
			for _, l := range MdLinks(tc.text) {
				if tc.text[l.Start:l.End] != l.Target {
					t.Errorf("span [%d,%d) = %q, target %q", l.Start, l.End, tc.text[l.Start:l.End], l.Target)
				}
				got = append(got, want{l.Target, l.Image, l.Definition})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("MdLinks(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

// The span covers the destination alone, so a writer keeps brackets, title and surroundings.
func TestMdLinksSpan(t *testing.T) {
	text := "see [t](<a b.md> \"T\") and [x]: y"
	ls := MdLinks(text)
	if len(ls) != 1 {
		t.Fatalf("got %v", ls)
	}
	if got := text[:ls[0].Start] + "NEW" + text[ls[0].End:]; got != "see [t](<NEW> \"T\") and [x]: y" {
		t.Errorf("rewrite = %q", got)
	}
}
