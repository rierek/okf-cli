package install

import (
	"errors"
	"fmt"
	"strings"
)

// A reader for the JSON5 of openclaw.json: it finds one member of an object and cuts out its
// value as text. It never writes (the file carries the user's comments and unquoted keys), and
// it understands what JSON5 adds that matters here: comments, single-quoted strings, bare keys
// and trailing commas.

var errJSON5 = errors.New("not readable as JSON5")

type json5 struct {
	s string
	i int
}

// skip passes whitespace and comments.
func (j *json5) skip() {
	for j.i < len(j.s) {
		switch {
		case strings.ContainsRune(" \t\r\n", rune(j.s[j.i])):
			j.i++
		case strings.HasPrefix(j.s[j.i:], "//"):
			if n := strings.IndexByte(j.s[j.i:], '\n'); n >= 0 {
				j.i += n
			} else {
				j.i = len(j.s)
			}
		case strings.HasPrefix(j.s[j.i:], "/*"):
			if n := strings.Index(j.s[j.i+2:], "*/"); n >= 0 {
				j.i += n + 4
			} else {
				j.i = len(j.s)
			}
		default:
			return
		}
	}
}

// str reads a quoted string at j.i and returns its text with escapes resolved.
func (j *json5) str() (string, bool) {
	if j.i >= len(j.s) || (j.s[j.i] != '"' && j.s[j.i] != '\'') {
		return "", false
	}
	q := j.s[j.i]
	var b strings.Builder
	for j.i++; j.i < len(j.s); j.i++ {
		switch c := j.s[j.i]; {
		case c == q:
			j.i++
			return b.String(), true
		case c == '\\' && j.i+1 < len(j.s):
			j.i++
			b.WriteByte(j.s[j.i])
		default:
			b.WriteByte(c)
		}
	}
	return "", false
}

// key reads an object key: a quoted string or a bare identifier.
func (j *json5) key() (string, bool) {
	if k, ok := j.str(); ok {
		return k, true
	}
	start := j.i
	for j.i < len(j.s) && (j.s[j.i] == '_' || j.s[j.i] == '$' || j.s[j.i] == '-' ||
		j.s[j.i] >= '0' && j.s[j.i] <= '9' || j.s[j.i]|0x20 >= 'a' && j.s[j.i]|0x20 <= 'z') {
		j.i++
	}
	return j.s[start:j.i], j.i > start
}

// value passes one value and returns its text.
func (j *json5) value() (string, bool) {
	j.skip()
	start := j.i
	switch {
	case j.i >= len(j.s):
		return "", false
	case j.s[j.i] == '"' || j.s[j.i] == '\'':
		if _, ok := j.str(); !ok {
			return "", false
		}
	case j.s[j.i] == '{' || j.s[j.i] == '[':
		for depth := 0; ; {
			j.skip()
			if j.i >= len(j.s) {
				return "", false
			}
			switch j.s[j.i] {
			case '"', '\'':
				if _, ok := j.str(); !ok {
					return "", false
				}
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
			j.i++
			if depth == 0 {
				break
			}
		}
	default:
		for j.i < len(j.s) && !strings.ContainsRune(",}] \t\r\n/", rune(j.s[j.i])) {
			j.i++
		}
		if j.i == start { // a closing bracket or a comma: no value here
			return "", false
		}
	}
	return j.s[start:j.i], true
}

// json5Member is the text of the value of key in the object text obj; found is false when the object
// has no such key. A key that occurs twice is an error: JSON5 readers differ in which one wins, so
// no answer is safe.
func json5Member(obj, key string) (val string, found bool, err error) {
	j := &json5{s: obj}
	if j.skip(); j.i >= len(j.s) || j.s[j.i] != '{' {
		return "", false, errJSON5
	}
	j.i++
	for {
		j.skip()
		if j.i >= len(j.s) {
			return "", false, errJSON5
		}
		if j.s[j.i] == '}' {
			return val, found, nil
		}
		k, ok := j.key()
		if !ok {
			return "", false, errJSON5
		}
		if j.skip(); j.i >= len(j.s) || j.s[j.i] != ':' {
			return "", false, errJSON5
		}
		j.i++
		v, ok := j.value()
		if !ok {
			return "", false, errJSON5
		}
		if k == key {
			if found {
				return "", false, fmt.Errorf("the key %q occurs twice", key)
			}
			val, found = v, true
		}
		if j.skip(); j.i < len(j.s) && j.s[j.i] == ',' {
			j.i++
		}
	}
}

// json5Strings are the string items of an array text; any other item is skipped.
func json5Strings(arr string) []string {
	j := &json5{s: arr}
	var out []string
	for j.i = 1; j.i < len(arr); {
		j.skip()
		if s, ok := j.str(); ok {
			out = append(out, s)
		} else if _, ok := j.value(); !ok {
			break
		}
		j.skip()
		if j.i < len(arr) && arr[j.i] == ',' {
			j.i++
		}
	}
	return out
}

// openclawEntry is mcp.servers.okf of the text of openclaw.json as the JSON model entryState reads:
// an object with its `command` and `args`; nil when the file has no such entry. An entry that is
// no object comes back as its text, which entryState counts as foreign.
func openclawEntry(text string) (any, error) {
	val := text
	for _, k := range []string{"mcp", "servers", "okf"} {
		v, found, err := json5Member(val, k)
		if err != nil || !found {
			return nil, err
		}
		val = v
	}
	if !strings.HasPrefix(val, "{") {
		return val, nil
	}
	entry := newObj()
	if cmd, found, _ := json5Member(val, "command"); found {
		if s, ok := (&json5{s: cmd}).str(); ok {
			entry.set("command", s)
		} else if strings.HasPrefix(cmd, "[") {
			entry.set("command", strList(json5Strings(cmd)...))
		}
	}
	if args, found, _ := json5Member(val, "args"); found && strings.HasPrefix(args, "[") {
		entry.set("args", strList(json5Strings(args)...))
	}
	return entry, nil
}
