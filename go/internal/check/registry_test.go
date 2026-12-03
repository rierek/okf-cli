package check

import (
	"slices"
	"strings"
	"testing"
)

// Every rule explains itself: a summary and a fix for all, a spec section for the okf/ rules.
func TestRegistryTextsComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Rules() {
		if seen[r.ID] {
			t.Errorf("rule %s is registered twice", r.ID)
		}
		seen[r.ID] = true
		if r.Summary == "" || r.Fix == "" {
			t.Errorf("rule %s lacks a summary or a fix hint", r.ID)
		}
		if strings.HasPrefix(r.ID, "okf/") && !strings.HasPrefix(r.Spec, "§") {
			t.Errorf("rule %s lacks a spec section: %q", r.ID, r.Spec)
		}
		if !slices.Contains([]string{SeverityError, SeverityWarning, SeverityInfo}, r.Severity) {
			t.Errorf("rule %s has severity %q", r.ID, r.Severity)
		}
	}
	for id := range ruleTexts {
		if !seen[id] {
			t.Errorf("texts for %s, which no rule registers", id)
		}
	}
}
