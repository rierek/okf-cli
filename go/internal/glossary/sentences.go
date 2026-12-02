package glossary

import (
	"regexp"
	"strings"
)

var sentenceEnd = regexp.MustCompile(`[.!?](?:\s|$)`)

// sentences counts the sentences of a text: a `.`, `!` or `?` followed by white space or the end
// ends one, and text after the last end counts as one more. ponytail: an abbreviation such as
// "e.g. " counts as an end; a smarter split if real summaries trip over it.
func sentences(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	n := len(sentenceEnd.FindAllStringIndex(text, -1))
	if !strings.ContainsAny(text[len(text)-1:], ".!?") {
		n++
	}
	return n
}
