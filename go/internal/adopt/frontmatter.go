package adopt

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	h1RE      = regexp.MustCompile(`(?m)^#\s+(.+)$`)
	numberRE  = regexp.MustCompile(`^\d+[.)]?\s+`)
	headingRE = regexp.MustCompile(`(?s)\A---\n.*?\n---\n`)
)

// titleDesc is the title and description of a text that has no frontmatter: the title is the first
// H1 without a leading number (the file name when there is none), the description the first
// sentence of the first paragraph line (at most 200 characters; the title when there is none).
func titleDesc(text, fallback string) (title, desc string) {
	body := headingRE.ReplaceAllString(text, "")
	title = fallback
	if m := h1RE.FindStringSubmatch(body); m != nil {
		title = numberRE.ReplaceAllString(strings.TrimSpace(m[1]), "")
	}
	para := ""
	for _, line := range strings.Split(body, "\n") {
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

func quote(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// withFrontmatter is text with the frontmatter of an adopted file in front: type, title,
// description and who generated it when. A text that already starts with frontmatter comes back as
// it is, with ok false.
func withFrontmatter(text, path, typ, by, at string) (out, title string, ok bool) {
	if strings.HasPrefix(text, "---\n") {
		return text, "", false
	}
	title, desc := titleDesc(text, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	return fmt.Sprintf("---\ntype: %s\ntitle: %s\ndescription: %s\ngenerated: { by: %s, at: %s }\n---\n\n%s",
		typ, quote(title), quote(desc), by, at, text), title, true
}
