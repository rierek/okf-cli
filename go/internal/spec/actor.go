package spec

import (
	"regexp"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
)

var schemeRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*$`)

// ParseActorText parses an actor (OKF §7): `<producer>/<version>` gives ("producer", the value),
// `<scheme>:<id>` gives (the scheme, the id as written). The value has no whitespace, the scheme is
// `[A-Za-z][A-Za-z0-9+.-]*`, the producer holds no `/` or `:`, and every part is non-empty; else ok
// is false. Only the scheme `human` names a person (§5.3).
func ParseActorText(value string) (kind, text string, ok bool) {
	i := strings.IndexAny(value, "/:")
	if i <= 0 || i == len(value)-1 || strings.ContainsFunc(value, unicode.IsSpace) {
		return "", "", false
	}
	if value[i] == '/' {
		return "producer", value, true
	}
	scheme := value[:i]
	if !schemeRE.MatchString(scheme) {
		return "", "", false
	}
	return scheme, value[i+1:], true
}

// ParseActor is ParseActorText for a frontmatter value: anything that is not a string is no actor.
func ParseActor(n *yaml.Node) (kind, text string, ok bool) {
	if !isStr(n) {
		return "", "", false
	}
	return ParseActorText(frontmatter.ScalarText(n))
}
