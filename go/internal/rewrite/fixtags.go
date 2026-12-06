package rewrite

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/check"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/complete"
	"github.com/rierek/okf-cli/go/internal/diffs"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/okflink"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/textout"
)

// scanTarget is the target gate of cmd_fix_xml_tags: a target that is not a
// directory below the root is not_found (a typo would otherwise scan nothing and exit 0).
func scanTarget(root, target string) error {
	if target != "" && !catalogue.RealFS.IsDir(catalogue.Join(root, trimSlashes(target))) {
		return okferr.Newf(okferr.NotFound, "not a directory: %s", target)
	}
	return nil
}

// trimSlashes is target.rstrip("/").
func trimSlashes(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

// relSlash is os.path.relpath(ap, root) with `/` separators.
func relSlash(root, ap string) (string, error) {
	rel, err := filepath.Rel(root, ap)
	return filepath.ToSlash(rel), err
}

// planFixXMLTags is Python fix_xml_like_tags: the angle-bracket placeholder chains wrapped in
// inline code across every non-reserved .md under target. It writes nothing and returns the
// number of files touched, the chains wrapped, the plan and the files that are not valid UTF-8.
//
// A file in a published or external bundle is left out and counted in readOnly.
func planFixXMLTags(root, target string, layout *okflink.Layout) (touched, chains int, plan []diffs.PlanEntry, skipped []string, readOnly []okflink.ReadOnlyCount, err error) {
	skipped = []string{}
	scopes, err := catalogue.ResolveScopes(root, target, false, false)
	if err != nil {
		return
	}
	for _, sc := range scopes {
		for ap := range catalogue.IterAllMd(sc.Path, false) {
			if catalogue.IsReserved(filepath.Base(ap)) {
				continue
			}
			if r, ro := layout.ReadOnly(ap); ro {
				readOnly = okflink.CountReadOnly(readOnly, r)
				continue
			}
			var rel, text string
			var ok bool
			if rel, err = relSlash(root, ap); err != nil {
				return
			}
			if text, ok, err = catalogue.ReadFileVerbatim(ap); err != nil {
				return
			}
			if !ok {
				skipped = append(skipped, rel)
				continue
			}
			doc := frontmatter.Read(text)
			masked, tokens := check.MaskCodeSpans(doc.Body)
			count := 0
			newMasked := check.XMLTagChainRE.ReplaceAllStringFunc(masked, func(chain string) string {
				if check.IsIgnorableChain(chain) {
					return chain
				}
				count++
				return "`" + chain + "`"
			})
			if count > 0 {
				newText := doc.Head + check.Unmask(newMasked, tokens)
				touched++
				chains += count
				plan = append(plan, diffs.PlanEntry{Path: rel, Old: &text, New: &newText})
			}
		}
	}
	return
}

// runFixXMLTags is Python cmd_fix_xml_tags.
func runFixXMLTags(root string, a *cli.Args) (any, error) {
	target := a.String("target")
	if err := scanTarget(root, target); err != nil {
		return nil, err
	}
	dry := a.Bool("check")
	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	if target != "" && !dry { // an explicit target refuses, a scope over several bundles skips
		if err := layout.RefuseWrite(catalogue.Join(root, trimSlashes(target))); err != nil {
			return nil, err
		}
	}
	touched, chains, plan, skipped, readOnly, err := planFixXMLTags(root, target, layout)
	if err != nil {
		return nil, err
	}
	files := diffs.UnifiedDiffs(plan, nil)
	if !dry {
		if err := diffs.WritePlan(root, plan); err != nil {
			return nil, err
		}
	}
	if a.JSON {
		nextStep(a, dry, touched)
		return pyjson.O("applied", !dry, "files", diffs.JSONFiles(files), "skipped", skipped, "read_only", okflink.ReadOnlyData(readOnly)), nil
	}
	verb := "wrapped"
	if dry {
		verb = "would wrap"
	}
	var tail strings.Builder
	for _, c := range readOnly {
		tail.WriteString(c.Text() + "\n")
	}
	fmt.Fprintf(&tail, "fix-xml-tags: %s %s in %s\n", verb, textout.Plural(chains, "chain", "chains"), textout.Plural(touched, "file", "files"))
	printFixReport(files, skipped, tail.String())
	nextStep(a, dry, touched)
	return nil, nil
}

// registerFixXMLTags attaches fix-xml-tags and its completer.
func registerFixXMLTags(app *cli.App) {
	app.Attach("fix-xml-tags", cli.Spec{
		Args: []cli.Arg{
			{Dest: "target", Nargs: cli.Optional, Help: "<bundle> or <bundle>/<subdir> (default: whole catalogue)"},
			{Flags: []string{"--check"}, Action: cli.StoreTrue, Help: "dry-run: report without writing"},
			cli.JSON(),
		},
		Handler: runFixXMLTags,
	})
	complete.Attach([]string{"fix-xml-tags"}, "target", complete.Scopes)
}
