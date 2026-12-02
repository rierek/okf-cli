package check_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"nas/volume1/data/git/okf-tools/go/internal/check"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// parityNow is the instant of every parity run; the recorded validate.py findings were captured
// with `--now` at the same instant (testdata/parity/README.md).
var parityNow = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// recordedFinding is the part of a validate.py finding the parity test compares.
type recordedFinding struct{ Path, Level, Code string }

// parityKey is the comparison key of a finding: code, level and bundle-relative path.
func parityKey(code, level, path string) string { return code + " " + level + " " + path }

// okfParityKeys are the keys of the okf findings that have a validate.py code; findings of rules
// without one (kc/ rules, okf/bundle/version) are not part of the comparison.
func okfParityKeys(findings []check.Finding) []string {
	codes := map[string]string{}
	for _, r := range check.Rules() {
		codes[r.ID] = r.Code
	}
	var keys []string
	for _, f := range findings {
		if code := codes[f.Rule]; code != "" {
			keys = append(keys, parityKey(code, f.Severity, f.Path))
		}
	}
	return keys
}

// parityMismatch compares two multisets of keys: the keys only okf has and the keys only validate.py
// recorded.
func parityMismatch(okf, recorded []string) (onlyOkf, onlyRecorded []string) {
	left := slices.Clone(recorded)
	for _, k := range okf {
		if i := slices.Index(left, k); i >= 0 {
			left = slices.Delete(left, i, i+1)
		} else {
			onlyOkf = append(onlyOkf, k)
		}
	}
	slices.Sort(onlyOkf)
	slices.Sort(left)
	return onlyOkf, left
}

func TestParityMismatch(t *testing.T) {
	onlyOkf, onlyRecorded := parityMismatch(
		[]string{"W105 warning a.md", "W105 warning a.md", "W101 warning b.md"},
		[]string{"W105 warning a.md", "E002 error c.md"})
	if want := []string{"W101 warning b.md", "W105 warning a.md"}; !slices.Equal(onlyOkf, want) {
		t.Errorf("only okf = %q, want %q", onlyOkf, want)
	}
	if want := []string{"E002 error c.md"}; !slices.Equal(onlyRecorded, want) {
		t.Errorf("only recorded = %q, want %q", onlyRecorded, want)
	}
	if a, b := parityMismatch([]string{"W105 warning a.md"}, []string{"W105 warning a.md"}); len(a)+len(b) != 0 {
		t.Errorf("equal sets differ: %q %q", a, b)
	}
}

func TestOkfParityKeysIgnoreRulesWithoutCode(t *testing.T) {
	var withCode, withoutCode string
	for _, r := range check.Rules() {
		if r.Code != "" && withCode == "" {
			withCode = r.ID
		}
		if r.Code == "" && withoutCode == "" {
			withoutCode = r.ID
		}
	}
	got := okfParityKeys([]check.Finding{
		{Rule: withCode, Severity: "warning", Path: "a.md"},
		{Rule: withoutCode, Severity: "warning", Path: "b.md"},
	})
	if len(got) != 1 || !strings.HasSuffix(got[0], " warning a.md") {
		t.Errorf("keys = %q, want the one rule with a validate.py code", got)
	}
}

// Every directory under testdata/parity is one bundle; its okf findings equal the recorded
// validate.py findings of <case>.json.
func TestValidatePyParity(t *testing.T) {
	spec.PinClock(parityNow)
	t.Cleanup(func() { spec.PinClock(time.Time{}) })
	cases, err := os.ReadDir("testdata/parity")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range cases {
		if !c.IsDir() {
			if name, ok := strings.CutSuffix(c.Name(), ".json"); ok {
				if info, err := os.Stat(filepath.Join("testdata/parity", name)); err != nil || !info.IsDir() {
					t.Errorf("%s has no fixture directory %s/", c.Name(), name)
				}
			}
			continue
		}
		n++
		t.Run(c.Name(), func(t *testing.T) {
			dir, err := filepath.Abs(filepath.Join("testdata/parity", c.Name()))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(dir + ".json")
			if err != nil {
				t.Fatalf("no recorded validate.py output: %v", err)
			}
			var recorded struct{ Findings []recordedFinding }
			if err := json.Unmarshal(raw, &recorded); err != nil {
				t.Fatalf("%s.json: %v", c.Name(), err)
			}
			var want []string
			for _, f := range recorded.Findings {
				want = append(want, parityKey(f.Code, f.Level, f.Path))
			}
			findings, err := check.RunChecks(dir, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			onlyOkf, onlyRecorded := parityMismatch(okfParityKeys(findings), want)
			if len(onlyOkf)+len(onlyRecorded) != 0 {
				t.Errorf("findings differ (code level path)\n  only okf:        %s\n  only validate.py: %s",
					fmt.Sprint(onlyOkf), fmt.Sprint(onlyRecorded))
			}
		})
	}
	if n == 0 {
		t.Fatal("no parity fixture under testdata/parity")
	}
}
