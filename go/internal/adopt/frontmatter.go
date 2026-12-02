package adopt

import (
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	h1RE     = regexp.MustCompile(`(?m)^#\s+(.+)$`)
	numberRE = regexp.MustCompile(`^\d+[.)]?\s+`)
)

// titleDesc is the title and description of a text without frontmatter: the title is the first
// H1 without a leading number (the file name when there is none), the description the first
// sentence of the first paragraph line (at most 200 characters; the title when there is none).
func titleDesc(text, fallback string) (title, desc string) {
	title = fallback
	if m := h1RE.FindStringSubmatch(text); m != nil {
		title = numberRE.ReplaceAllString(strings.TrimSpace(m[1]), "")
	}
	para := ""
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") ||
			strings.ContainsAny(l[:1], "|-*>") || strings.HasPrefix(l, "```") {
			continue
		}
		para = l
		break
	}
	desc = title
	if para != "" {
		desc = firstSentence(para)
	}
	if r := []rune(desc); len(r) > 200 {
		desc = string(r[:200])
	}
	return title, desc
}

// firstSentence is s up to the first `.`, `!` or `?` that is followed by white space.
func firstSentence(s string) string {
	for i := 0; i+1 < len(s); i++ {
		if strings.IndexByte(".!?", s[i]) >= 0 && (s[i+1] == ' ' || s[i+1] == '\t') {
			return s[:i+1]
		}
	}
	return s
}

// withFrontmatter is text with the frontmatter of an adopted file in front: type, title,
// description and who generated it when. A text that already starts with frontmatter comes back as
// it is, with ok false.
func withFrontmatter(text, path, typ, by, at string) (out, title string, ok bool) {
	if strings.HasPrefix(text, "---\n") {
		return text, "", false
	}
	title, desc := titleDesc(text, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	return "---\n" + frontmatterYAML(typ, title, desc, by, at) + "---\n\n" + text, title, true
}

// frontmatterYAML is the frontmatter block of an adopted file. The YAML encoder quotes every value
// that needs it (a type with `: `, an actor with `,`); `at` stays a plain timestamp.
func frontmatterYAML(typ, title, desc, by, at string) string {
	str := func(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }
	generated := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		str("by"), str(by), str("at"), str(at),
	}}
	doc := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		str("type"), str(typ), str("title"), str(title), str("description"), str(desc), str("generated"), generated,
	}}
	out, err := yaml.Marshal(doc)
	if err != nil { // a tree of strings and one timestamp always encodes
		panic(err)
	}
	// the encoder quotes a timestamp that stands as a string; the spec shows it plain
	s := strings.Replace(string(out), `"`+at+`"`, at, 1)
	return strings.Replace(s, "'"+at+"'", at, 1)
}
