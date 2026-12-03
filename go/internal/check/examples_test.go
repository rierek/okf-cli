package check_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"nas/volume1/data/git/okf-tools/go/internal/check"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
)

// The four example bundles of the spec (testdata/okf-examples, spec commit 527e81a) are the reference
// for a conformant bundle: validate.py --strict finds nothing in them at the parity instant.
func TestSpecExampleBundlesAreClean(t *testing.T) {
	spec.PinClock(parityNow)
	t.Cleanup(func() { spec.PinClock(time.Time{}) })
	for _, name := range []string{"acme_retail", "crypto_bitcoin", "ga4", "stackoverflow"} {
		t.Run(name, func(t *testing.T) {
			dir, err := filepath.Abs(filepath.Join("testdata/okf-examples", name))
			if err != nil {
				t.Fatal(err)
			}
			findings, err := check.RunChecks(dir, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range findings {
				if f.Severity != check.SeverityInfo {
					t.Errorf("%s %s %s: %s", f.Severity, f.Rule, f.Path, f.Message)
				}
			}
		})
	}
}

// validateCodes are the 33 codes of validate.py at spec commit 527e81a (D83): each is the Code of a
// registry rule and has at least one recorded parity fixture.
var validateCodes = []string{
	"E002", "E004", "E005", "E006", "E007",
	"W101", "W102", "W103", "W104", "W105", "W106", "W107", "W108", "W109", "W110", "W111", "W112", "W113",
	"W114", "W115", "W116", "W117", "W118", "W119", "W120", "W122", "W123", "W125", "W126",
	"I201", "I203", "I204", "I205",
}

func TestEveryValidateCodeHasARuleAndAFixture(t *testing.T) {
	if len(validateCodes) != 33 {
		t.Fatalf("%d codes listed, want 33", len(validateCodes))
	}
	ruleCodes := map[string]bool{}
	for _, r := range check.Rules() {
		if r.Code != "" {
			ruleCodes[r.Code] = true
		}
	}
	recorded := map[string]bool{}
	files, err := filepath.Glob("testdata/parity/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var rec struct{ Findings []recordedFinding }
		if err := json.Unmarshal(raw, &rec); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, r := range rec.Findings {
			recorded[r.Code] = true
		}
	}
	for _, code := range validateCodes {
		if !ruleCodes[code] {
			t.Errorf("%s is the validate.py code of no registry rule", code)
		}
		if !recorded[code] {
			t.Errorf("%s has no parity fixture", code)
		}
	}
	for code := range ruleCodes {
		if !slices.Contains(validateCodes, code) {
			t.Errorf("rule code %s is not a validate.py code", code)
		}
	}
}
