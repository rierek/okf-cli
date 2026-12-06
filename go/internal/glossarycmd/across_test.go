package glossarycmd_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// acrossRun is `okf glossary <args>` in a root of testdata/across with the user config of
// testdata/across/<config>: XDG_CONFIG_HOME always points there, so no test reads the real
// ~/.config.
func acrossRun(t *testing.T, config, root string, args ...string) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("testdata", "across", config))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", abs)
	return run(t, filepath.Join("testdata", "across", root), args...)
}

func TestShowAcrossRegistersGoldens(t *testing.T) {
	for _, c := range []struct {
		name         string
		config, root string
		args         []string
	}{
		// US 10: a register the host does not map is skipped with a note; the rest still answers
		{"across-unmapped", "config-no-tem", "root", []string{"show", "Aktivität", "--available"}},
		{"across-unmapped-json", "config-no-tem", "root", []string{"show", "Interface", "--available", "--json"}},
		{"across-mapped", "config-full", "root", []string{"show", "Aktivität", "--available"}},
		{"across-mapped-json", "config-full", "root", []string{"show", "Aktivität", "--available", "--json"}},
		// R2: the default view holds own and referenced terms
		{"across-default-own-only", "config-full", "root", []string{"show", "Aktivität"}},
		{"across-default-hides-unreferenced", "config-full", "root", []string{"show", "Vorlage"}},
		{"across-referenced-by-name", "config-full", "root", []string{"show", "Capability"}},
		{"across-available", "config-full", "root", []string{"show", "Vorlage", "--available"}},
		// R1, R40: a bare ID lists every hit with its scope; the scope part of a handle is binding
		{"across-bare-id", "config-full", "root", []string{"show", "1b01"}},
		{"across-pointer-termref-target", "config-full", "root", []string{"show", "softarch.trm.capability#9dc1"}},
		{"across-pointer-unreferenced", "config-full", "root", []string{"show", "tem.trm.old-slug#8f08"}},
		{"across-pointer-wrong-scope", "config-full", "root", []string{"show", "ham.trm.vorlage#8f08"}},
		{"across-pointer-unmapped-scope", "config-no-tem", "root", []string{"show", "tem.trm.vorlage#8f08"}},
		{"across-removed-id", "config-full", "root", []string{"show", "7a07"}},
		{"across-name-like-id", "config-full", "root", []string{"show", "cafe"}},
		// R5: a referenced foreign draft is invisible, by name, by pointer and with --available
		{"across-foreign-draft-hidden", "config-full", "root", []string{"show", "Hidden"}},
		{"across-foreign-draft-pointer-hidden", "config-full", "root", []string{"show", "softarch.trm.hidden#bb0b", "--available"}},
		// R5: an own draft stays visible
		{"across-own-draft", "config-full", "root", []string{"show", "Entwurf"}},
		// US 10: at a KC root the published copies count, the host mapping does not
		{"across-kc", "config-full", "kc", []string{"show", "Aktivität"}},
		{"across-kc-published-only-term", "config-full", "kc", []string{"show", "Veröffentlicht"}},
		{"across-kc-mapped-copy-not-read", "config-full", "kc", []string{"show", "Vorlage"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			golden(t, c.name, acrossRun(t, c.config, c.root, c.args...))
		})
	}
}

// A mapped path without a file skips that register, the others answer, the exit code stays 0. The
// note names the host path, which differs per machine, so no golden.
func TestShowSkipsMappedRegisterWithMissingFile(t *testing.T) {
	got := acrossRun(t, "config-missing", "root", "show", "Capability")
	for _, want := range []string{"exit: 0\n", "softarch.trm.capability#9dc1  term  [referenced from softarch]", "skip register 'tem': file ", "gone.jsonl does not exist"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestListGoldens(t *testing.T) {
	for _, c := range []struct {
		name         string
		config, root string
		args         []string
	}{
		// US 7: the own terms, then the foreign terms the own register references; the unreferenced
		// ones of the included registers stay out
		{"list-across", "config-full", "root", []string{"list"}},
		{"list-across-json", "config-full", "root", []string{"list", "--json"}},
		{"list-across-unmapped", "config-no-tem", "root", []string{"list"}},
		// US 7: a KC root has no register of its own, though it reads published copies
		{"list-kc", "config-full", "kc", []string{"list"}},
		{"list-kc-json", "config-full", "kc", []string{"list", "--json"}},
		{"export-kc", "config-full", "kc", []string{"export"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			golden(t, c.name, acrossRun(t, c.config, c.root, c.args...))
		})
	}
}

func TestListWithoutRegisterIsAnError(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"list-no-declaration", []string{"list"}},
		{"list-no-declaration-json", []string{"list", "--json"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			golden(t, c.name, run(t, filepath.Join("testdata", "root-undeclared"), c.args...))
		})
	}
}
