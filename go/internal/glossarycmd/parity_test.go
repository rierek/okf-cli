package glossarycmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/volume1/data/git/okf-tools/go/internal/glossary"
)

// The register line and `show --json` come out of the one encoder: extension numbers and text read
// back as Python's json.dumps writes them, and an integer above 2^53 keeps its digits.
func TestRegisterLineAndShowJSONEncodeExtensionFieldsAlike(t *testing.T) {
	const ext = `"x_big": 9007199254740993, "x_count": 3, "x_ratio": 1e-07, "x_sep": "a` + "\u2028" + `b"`
	line := `{"id": "7f01", "handle": "demo.trm.zed", "kind": "term", "name": "Zed", "summary": "S.", ` + ext + `}`
	root := rootCopy(t, "root")
	file := filepath.Join(root, "b", "register.jsonl")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, append(data, line+"\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := glossary.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	rec := reg.ByID("7f01")[0]
	if got := rec.JSON(); got != line {
		t.Errorf("register line:\n got %s\nwant %s", got, line)
	}
	if show := run(t, root, "show", "--json", "Zed"); !strings.Contains(show, ext+"}") {
		t.Errorf("show --json lacks %s:\n%s", ext, show)
	}
}
