package yamlpatch

import "go.yaml.in/yaml/v3"

// setPath replaces the scalar at a key path below a top-level key. A step is a string (a mapping key)
// or an int (a list index). Only the bytes of the scalar change: quote style and the trailing comment
// stay. A missing node, a non-scalar, a multi-line or block scalar and a node inside flow style are
// refused.
func (p *patcher) setPath(path []any, v Value) error {
	switch v.(type) {
	case strValue, plainValue:
	default:
		return reject("a set-path edit takes a string or a typed scalar")
	}
	key, ok := firstKey(path)
	if !ok {
		return reject("a key path starts with a key")
	}
	pr, i, err := p.target(key)
	if err != nil {
		return err
	}
	n, slot := pr.val, &p.want.kids[i+1]
	limit, minIndent := pr.next, indentOf(p.lines[pr.line])+1
	for _, step := range path[1:] {
		if n.Style&yaml.FlowStyle != 0 {
			return reject("the node at the key path is inside flow style")
		}
		d := *slot
		switch s := step.(type) {
		case string:
			j := mapIndex(n, s)
			if n.Kind != yaml.MappingNode || j < 0 {
				return reject("the key path has no key %q", s)
			}
			if j+2 < len(n.Content) {
				limit = n.Content[j+2].Line - 1
			}
			k := n.Content[j]
			minIndent = byteCol(p.lines[k.Line-1], k.Column) + 1
			n, slot = n.Content[j+1], &d.kids[d.pairIndex(s)+1]
		case int:
			if n.Kind != yaml.SequenceNode || s < 0 || s >= len(n.Content) {
				return reject("the key path has no list item %d", s)
			}
			_, dc, err := p.dashOf(n, s)
			if err != nil {
				return err
			}
			if s+1 < len(n.Content) {
				if limit, _, err = p.dashOf(n, s+1); err != nil {
					return err
				}
			}
			minIndent = dc + 1
			n, slot = n.Content[s], &d.kids[s]
		default:
			return reject("a key path step is a key or a list index")
		}
	}
	if n.Kind != yaml.ScalarNode {
		return reject("the node at the key path is a list or a mapping; a set-path edit takes a scalar")
	}
	if isBlockScalar(n) || !p.oneLine(n, limit, minIndent) {
		return reject("the scalar at the key path spans several lines")
	}
	if err := p.setScalar(n, v, ctxValue, limit, minIndent); err != nil {
		return err
	}
	*slot = datumOf(v)
	return nil
}

func firstKey(path []any) (string, bool) {
	if len(path) == 0 {
		return "", false
	}
	key, ok := path[0].(string)
	return key, ok
}

// mapIndex is the index in n.Content of the value of the string key, or -1.
func mapIndex(n *yaml.Node, key string) int {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if k := n.Content[i]; k.Kind == yaml.ScalarNode && k.ShortTag() == "!!str" && k.Value == key {
			return i
		}
	}
	return -1
}

// oneLine reports whether the plain or quoted scalar n sits on one line.
func (p *patcher) oneLine(n *yaml.Node, limit, minIndent int) bool {
	l0 := n.Line - 1
	c0 := byteCol(p.lines[l0], n.Column)
	if isQuoted(n) {
		el, _, ok := p.scanQuoted(l0, c0, n.Style&yaml.SingleQuotedStyle != 0)
		return ok && el == l0
	}
	if n.Style == 0 && n.Value == "" && n.ShortTag() == "!!null" {
		return true
	}
	el, _ := p.plainEnd(l0, c0, limit, minIndent)
	return el == l0
}
