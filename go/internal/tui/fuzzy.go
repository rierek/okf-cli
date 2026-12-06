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
//
// It matches `*query*` in one pass: on a mismatch it backtracks to the last `*` only, so the time
// is O(len(query)·len(text)) however many `*` the query holds.
func entryMatch(query, text string) bool {
	p := append(append([]rune{'*'}, []rune(strings.ToLower(query))...), '*')
	t := []rune(strings.ToLower(text))
	pi, ti, star, mark := 0, 0, -1, 0 // star: the last `*` of p; mark: the text position it covers up to
	for ti < len(t) {
		if pi == len(p) { // the closing `*` is reached: it covers the rest of the text
			return true
		}
		switch {
		case p[pi] == '*':
			star, mark = pi, ti
			pi++
		case p[pi] == '?' || p[pi] == t[ti]:
			pi++
			ti++
		case star >= 0:
			mark++
			pi, ti = star+1, mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}
