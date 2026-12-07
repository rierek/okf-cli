package check

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/tagwrite"
)

// Finding is one violation of one rule: the rule ID, the severity the registry gives that rule, the
// catalogue-relative path and the message, in that order (the order of the JSON fields too).
type Finding struct {
	Rule, Severity, Path, Message string
}

// FindingOf is Python finding_of: the Finding for ruleID with the severity of the registry. An ID
// no rule registers is a programming error and panics; a severity is never defaulted.
func FindingOf(ruleID, path, message string) Finding {
	if r := ruleByID(ruleID); r != nil {
		return Finding{ruleID, r.Severity, path, message}
	}
	panic("check: no rule " + pytext.ReprStr(ruleID) + " is registered")
}

// ruleCount is one row of the summary: a rule, its severity and how many findings it has.
type ruleCount struct {
	rule, severity string
	count          int
}

// summarize counts the findings per rule: errors before warnings before info, within a severity
// the most findings first, then by rule ID.
func summarize(findings []Finding) []ruleCount {
	var rows []ruleCount
	for _, f := range findings {
		i := slices.IndexFunc(rows, func(r ruleCount) bool { return r.rule == f.Rule })
		if i < 0 {
			rows = append(rows, ruleCount{f.Rule, f.Severity, 0})
			i = len(rows) - 1
		}
		rows[i].count++
	}
	slices.SortFunc(rows, func(a, b ruleCount) int {
		if ra, rb := severityRank(a.severity), severityRank(b.severity); ra != rb {
			return ra - rb
		}
		if a.count != b.count {
			return b.count - a.count
		}
		return strings.Compare(a.rule, b.rule)
	})
	return rows
}

// fixOf is the one-line fix hint of a rule ("" for an ID no rule registers).
func fixOf(ruleID string) string {
	if r := ruleByID(ruleID); r != nil {
		return r.Fix
	}
	return ""
}

// MigrateAdvised is whether the Next line may advise `okf migrate`: a bundle with an okf/bundle/version
// finding is one that `okf migrate` moves to 0.3. A bundle that a blocker holds at its version (an
// ambiguous link, a link only the legacy reading resolves) is not, and advising the command for it
// misleads: a second run plans nothing. When migrate cannot plan, it reports why itself: advise.
func MigrateAdvised(root, mount string, findings []Finding) bool {
	var paths []string
	for _, f := range findings {
		if f.Rule == "okf/bundle/version" {
			paths = append(paths, f.Path)
		}
	}
	if len(paths) == 0 {
		return false
	}
	bumps, err := tagwrite.AnyVersionBump(root, mount, paths)
	return bumps || err != nil
}

// ReportFindings is Python report_findings, the one place that decides what counts: a finding
// counts when its severity is error, or a warning under strict; an info finding never counts and
// strict never changes a severity. Errors come before warnings and warnings before info, each group by path, ties in input order, so
// the order does not depend on the walk of the file system.
//
// The text report has a summary table (rule, severity, count, what to do; errors first, then the most findings), the
// findings grouped by rule in the same order as a table of path and message, and the totals as the
// last line: `<n> VIOLATIONS (<counted severities>) · also listed: <the others>`, or
// `OK — 0 violations` when nothing counts. The next step, where a rule names one, goes through
// envelope.Next after the totals, in text and in JSON. It has no escape sequences, terminal or not. In JSON mode
// the data is {"findings": [...], "summary": [...]}: one row per finding with the `spec` and `fix` of
// its rule, and one row per rule with its severity, count and fix; nothing is written.
//
// advise is whether the next step is printed: see MigrateAdvised.
//
// In text mode the report is written to stdout and the data is nil. When any finding counts the
// error is the non_conformant class, carrying the data in JSON mode: the report is out before the
// error, so it is never lost to the exit.
func ReportFindings(findings []Finding, strict, asJSON, advise bool) (any, error) {
	counting := 0
	for _, f := range findings {
		if f.Severity == SeverityError || (strict && f.Severity == SeverityWarning) {
			counting++
		}
	}
	ordered := slices.Clone(findings)
	slices.SortStableFunc(ordered, func(a, b Finding) int {
		if ra, rb := severityRank(a.Severity), severityRank(b.Severity); ra != rb {
			return ra - rb
		}
		return strings.Compare(a.Path, b.Path)
	})
	summary := summarize(findings)
	if asJSON {
		rows := make([]pyjson.Obj, len(ordered))
		for i, f := range ordered {
			var specSection, profile string
			if r := ruleByID(f.Rule); r != nil {
				specSection, profile = r.Spec, r.profile()
			}
			rows[i] = pyjson.O("rule", f.Rule, "severity", f.Severity, "path", f.Path, "message", f.Message,
				"spec", specSection, "profile", profile, "fix", fixOf(f.Rule))
		}
		perRule := make([]pyjson.Obj, len(summary))
		for i, s := range summary {
			var profile string
			if r := ruleByID(s.rule); r != nil {
				profile = r.profile()
			}
			perRule[i] = pyjson.O("rule", s.rule, "severity", s.severity, "profile", profile, "count", s.count,
				"fix", fixOf(s.rule))
		}
		result := pyjson.O("findings", rows, "summary", perRule)
		adviseMigrate(summary, advise)
		if counting > 0 {
			return nil, okferr.WithResult(okferr.NonConformant, "", result)
		}
		return result, nil
	}
	var sb strings.Builder
	if len(findings) > 0 {
		writeSummary(&sb, summary)
		for _, s := range summary {
			sb.WriteByte('\n')
			writeGroup(&sb, s, ordered)
		}
		sb.WriteByte('\n')
	}
	if counting > 0 {
		fmt.Fprintf(&sb, "%d VIOLATIONS %s\n", counting, totals(summary, strict))
	} else {
		sb.WriteString("OK — 0 violations\n")
	}
	stdio.Print(sb.String())
	adviseMigrate(summary, advise)
	if counting > 0 {
		return nil, okferr.New(okferr.NonConformant, "")
	}
	return nil, nil
}

// adviseMigrate sets the Next step of the first rule in summary that has one, unless advise is off.
func adviseMigrate(summary []ruleCount, advise bool) {
	if !advise {
		return
	}
	for _, s := range summary {
		if next, ok := nextSteps[s.rule]; ok {
			envelope.Next(next)
			return
		}
	}
}

// width is the display width of s in runes; the report pads by it, so a non-ASCII path keeps its column.
func width(s string) int { return utf8.RuneCountInString(s) }

func padTo(s string, n int) string { return s + strings.Repeat(" ", max(n-width(s), 0)) }

// hintWidth is the width at which the WHAT TO DO column wraps; a continuation line keeps the column.
const hintWidth = 72

// wrap breaks text at spaces into lines of at most n runes; a word longer than n stays whole.
func wrap(text string, n int) []string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(text) {
		if line != "" && width(line)+1+width(w) > n {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	return append(lines, line)
}

// writeSummary writes the table rule, severity, count, what to do; count is right-aligned and a long
// hint wraps inside its column.
func writeSummary(sb *strings.Builder, summary []ruleCount) {
	ruleW, countW := width("RULE"), width("COUNT")
	for _, s := range summary {
		ruleW = max(ruleW, width(s.rule))
	}
	indent := strings.Repeat(" ", ruleW+2+width("SEVERITY")+2+countW+2)
	row := func(rule, severity, count, fix string) {
		lines := wrap(fix, hintWidth)
		fmt.Fprintf(sb, "%s  %s  %s  %s\n", padTo(rule, ruleW), padTo(severity, width("SEVERITY")),
			strings.Repeat(" ", countW-width(count))+count, lines[0])
		for _, l := range lines[1:] {
			sb.WriteString(indent + l + "\n")
		}
	}
	row("RULE", "SEVERITY", "COUNT", "WHAT TO DO")
	for _, s := range summary {
		row(s.rule, s.severity, fmt.Sprint(s.count), fixOf(s.rule))
	}
}

// maxPathColumn caps the path column of a group: a longer path overruns its row and leaves the other rows narrow.
const maxPathColumn = 60

// writeGroup writes the findings of one rule as a table of path and message under the rule name.
func writeGroup(sb *strings.Builder, s ruleCount, ordered []Finding) {
	fmt.Fprintf(sb, "%s (%s, %d)\n", s.rule, s.severity, s.count)
	pathW := width("PATH")
	for _, f := range ordered {
		if f.Rule == s.rule {
			pathW = max(pathW, min(width(f.Path), maxPathColumn))
		}
	}
	fmt.Fprintf(sb, "  %s  %s\n", padTo("PATH", pathW), "MESSAGE")
	for _, f := range ordered {
		if f.Rule == s.rule {
			fmt.Fprintf(sb, "  %s  %s\n", padTo(f.Path, pathW), f.Message)
		}
	}
}

// totals names the severities that count (errors, plus warnings under strict) in parentheses and the
// others after "also listed": "(175 errors) · also listed: 1316 warnings, 704 info".
func totals(summary []ruleCount, strict bool) string {
	var counted, listed []string
	for _, sev := range []string{SeverityError, SeverityWarning, SeverityInfo} {
		n := 0
		for _, s := range summary {
			if s.severity == sev {
				n += s.count
			}
		}
		text := fmt.Sprintf("%d %s", n, sev)
		if n != 1 && sev != SeverityInfo {
			text += "s"
		}
		switch {
		case n == 0:
		case sev == SeverityError || strict && sev == SeverityWarning:
			counted = append(counted, text)
		default:
			listed = append(listed, text)
		}
	}
	out := "(" + strings.Join(counted, ", ") + ")"
	if len(listed) > 0 {
		out += " · also listed: " + strings.Join(listed, ", ")
	}
	return out
}

// severityRank orders the severities in a report: error, warning, info.
func severityRank(severity string) int {
	switch severity {
	case SeverityError:
		return 0
	case SeverityWarning:
		return 1
	}
	return 2
}

// IgnorePatterns is Python ignore_patterns: the suppression set, every --ignore pattern plus the
// `ignore_rules` array of the `.okf.toml` table config. A value that is not an array of strings is
// announced as a call note and contributes nothing: the safe direction is more findings, never
// fewer.
func IgnorePatterns(config map[string]any, flagPatterns []string) []string {
	patterns := slices.Clone(flagPatterns)
	v, ok := config["ignore_rules"]
	if !ok {
		return patterns
	}
	if list, isList := v.([]any); isList {
		var strs []string
		for _, x := range list {
			s, isStr := x.(string)
			if !isStr {
				strs = nil
				isList = false
				break
			}
			strs = append(strs, s)
		}
		if isList {
			return append(patterns, strs...)
		}
	}
	envelope.Note("ignore_rules must be an array of rule-ID patterns; got " + pytext.Repr(v) +
		" — it suppresses no rule")
	return patterns
}

// IsSuppressed is Python is_suppressed. `*` is the only metacharacter and only as the last
// character: that pattern matches every ID that starts with the text before it; any other pattern
// matches only the identical ID.
func IsSuppressed(ruleID string, patterns []string) bool {
	for _, p := range patterns {
		if prefix, star := strings.CutSuffix(p, "*"); star {
			if strings.HasPrefix(ruleID, prefix) {
				return true
			}
		} else if ruleID == p {
			return true
		}
	}
	return false
}
