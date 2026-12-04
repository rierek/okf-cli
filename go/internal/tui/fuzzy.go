// Copied from lif internal/tui/fuzzy.go at commit d0cd455.

package tui

import "strings"

// fuzzyMatch reports whether query is a (case-insensitive, rune-based) subsequence of target. An
// empty query matches everything.
func fuzzyMatch(query, target string) bool {
	q := []rune(strings.ToLower(query))
	t := []rune(strings.ToLower(target))
	i := 0
	for _, tc := range t {
		if i < len(q) && tc == q[i] {
			i++
		}
	}
	return i == len(q)
}

// entryMatch reports whether text holds query, ignoring case: as a substring, where `*` in the
// query stands for any run of characters and `?` for any one. An empty query matches everything.
// The filters of the Tags and Types views and of the glossary tree use it; the menus and the
// palette keep the subsequence match of fuzzyMatch.
func entryMatch(query, text string) bool {
	q, t := []rune(strings.ToLower(query)), []rune(strings.ToLower(text))
	for start := 0; start <= len(t); start++ {
		if wildcardPrefix(q, t[start:]) {
			return true
		}
	}
	return false
}

// wildcardPrefix reports whether pattern q matches a prefix of t. ponytail: backtracking, which is
// quadratic per `*` in the worst case; a query is a few words.
func wildcardPrefix(q, t []rune) bool {
	for i, c := range q {
		switch c {
		case '*':
			rest := q[i+1:]
			for ; ; t = t[1:] {
				if wildcardPrefix(rest, t) {
					return true
				}
				if len(t) == 0 {
					return false
				}
			}
		case '?':
			if len(t) == 0 {
				return false
			}
			t = t[1:]
		default:
			if len(t) == 0 || t[0] != c {
				return false
			}
			t = t[1:]
		}
	}
	return true
}
