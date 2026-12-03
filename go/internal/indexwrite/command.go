package indexwrite

import (
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/complete"
	"nas/volume1/data/git/okf-tools/go/internal/diffs"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/stdio"
)

// Register attaches reindex with its completer.
func Register(app *cli.App) {
	app.Attach("reindex", cli.Spec{
		Args: []cli.Arg{
			{Dest: "target", Help: "<bundle> or <bundle>/<subdir>"},
			{Flags: []string{"--init"}, Action: cli.StoreTrue,
				Help: "recursively migrate marker-less flat index.md in the subtree to managed marker blocks " +
					"(bespoke multi-section indexes are skipped + flagged)"},
			{Flags: []string{"--check"}, Action: cli.StoreTrue,
				Help: "dry-run: with --init preview conversions; else report stale + uncovered. No writes"},
			{Flags: []string{"--force"}, Action: cli.StoreTrue,
				Help: "with --init, also flatten a pure multi-section listing (prose/tables still refuse)"},
			cli.JSON(),
		},
		Handler: runReindex,
	})
	complete.Attach([]string{"reindex"}, "target", complete.Scopes)
}

// refuseReadOnly refuses a write run whose target lies in a published or external bundle, before
// anything is planned. A target above the bundles (the catalogue root) is no refusal: dropReadOnly
// leaves their files out of the plan.
func refuseReadOnly(layout *okflink.Layout, tp string) error {
	return layout.RefuseWriteVia(tp, func(source, sub string) string {
		return "okf --root " + source + " reindex " + sub
	})
}

// nothingChecked is the result of `reindex --check` on a target inside a read-only bundle: there is
// nothing to fix here, so there is nothing to report as clean either.
func nothingChecked(r okflink.ReadOnlyReason, asJSON bool) any {
	if !asJSON {
		stdio.Printf("nothing checked: %s is read-only (%s)\n", r.Bundle, r)
		return nil
	}
	return pyjson.O("applied", false, "init", nil, "updated", []string{}, "skipped", []string{},
		"stale", []string{}, "uncovered", []string{}, "unreadable", []string{},
		"read_only", okflink.ReadOnlyData([]okflink.ReadOnlyCount{{Reason: r}}), "files", diffs.JSONFiles(nil))
}

// dropReadOnly takes the files of read-only bundles out of a plan and out of the lists the run
// reports (write run and --check alike: drift there cannot be fixed from this catalogue), and counts
// the plan entries it dropped per bundle.
func dropReadOnly(layout *okflink.Layout, root string, plan []diffs.PlanEntry, info ReindexInfo) ([]diffs.PlanEntry, ReindexInfo, []okflink.ReadOnlyCount) {
	readOnly := func(rel string) bool {
		_, ro := layout.ReadOnly(catalogue.Join(root, rel))
		return ro
	}
	var counts []okflink.ReadOnlyCount
	kept := make([]diffs.PlanEntry, 0, len(plan))
	for _, e := range plan {
		if r, ro := layout.ReadOnly(catalogue.Join(root, e.Path)); ro {
			counts = okflink.CountReadOnly(counts, r)
			continue
		}
		kept = append(kept, e)
	}
	info.Stale = slices.DeleteFunc(slices.Clone(info.Stale), readOnly)
	info.Skipped = slices.DeleteFunc(slices.Clone(info.Skipped), readOnly)
	info.Init = slices.DeleteFunc(slices.Clone(info.Init), func(r InitResult) bool { return readOnly(r.Rel) })
	info.NoVersion = slices.DeleteFunc(slices.Clone(info.NoVersion), readOnly)
	return kept, info, counts
}

// runReindex is Python cmd_reindex.
func runReindex(root string, a *cli.Args) (any, error) {
	target := strings.TrimRight(a.String("target"), "/")
	tp := catalogue.Join(root, target)
	if !catalogue.RealFS.IsDir(tp) {
		return nil, okferr.Newf(okferr.NotFound, "not a directory: %s", target)
	}
	init, check, asJSON := a.Bool("init"), a.Bool("check"), a.JSON
	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	if check {
		if r, ro := layout.ReadOnly(tp); ro {
			return nothingChecked(r, asJSON), nil
		}
	} else if err := refuseReadOnly(layout, tp); err != nil {
		return nil, err
	}
	plan, info, err := PlanReindex(root, tp, init, a.Bool("force"), catalogue.RealFS)
	if err != nil {
		return nil, err
	}
	plan, info, readOnly := dropReadOnly(layout, root, plan, info)
	if !check {
		for _, rel := range info.NoVersion {
			envelope.Note(rel + " got frontmatter without okf_version; run `okf migrate` to declare the version")
		}
	}
	files := diffs.UnifiedDiffs(plan, nil)
	if !check {
		if err := diffs.WritePlan(root, plan); err != nil {
			return nil, err
		}
	}
	stale, skipped := info.Stale, info.Skipped
	changed, shownStale := []string{}, []string{}
	if !check {
		changed = stale
	}
	if check && !init {
		shownStale = stale
	}
	result := pyjson.O("applied", !check, "init", nil, "updated", changed, "skipped", skipped,
		"stale", shownStale, "uncovered", []string{}, "unreadable", info.Unreadable,
		"read_only", okflink.ReadOnlyData(readOnly), "files", diffs.JSONFiles(files))
	verb, nConv, nSkip := "", 0, 0
	if init {
		verb = "converted"
		if check {
			verb = "would convert"
		}
		converted, skippedInit := []string{}, []pyjson.Obj{}
		for _, r := range info.Init {
			switch r.Status {
			case StatusConverted:
				nConv++
				converted = append(converted, r.Rel)
			case StatusAlreadyManaged:
			default:
				nSkip++
				skippedInit = append(skippedInit, pyjson.O("path", r.Rel, "reason", r.Status))
			}
		}
		result.Set("init", pyjson.O("converted", converted, "skipped", skippedInit))
	}
	if !asJSON {
		diffs.PrintFiles(stdio.Writer, files)
		for _, rel := range info.Unreadable {
			stdio.Printf("skipped (not valid UTF-8)  %s\n", rel)
		}
		for _, c := range readOnly {
			stdio.Println(c.Text())
		}
		if init {
			for _, r := range info.Init {
				switch r.Status {
				case StatusConverted:
					stdio.Printf("%-14s %s\n", verb, r.Rel)
				case StatusAlreadyManaged:
				default:
					stdio.Printf("%-14s %s  (%s)\n", "skipped", r.Rel, r.Status)
				}
			}
			stdio.Printf("init: %d %s, %d skipped\n", nConv, verb, nSkip)
		}
	}
	if check {
		if init {
			return result, nil // --init --check = final-text preview of the write run
		}
		uncovered, err := UncoveredIndexDirs(root, tp)
		if err != nil {
			return nil, err
		}
		uncovered = slices.DeleteFunc(uncovered, func(rel string) bool {
			_, ro := layout.ReadOnly(catalogue.Join(root, rel))
			return ro
		})
		result.Set("uncovered", uncovered)
		if !asJSON {
			for _, p := range stale {
				stdio.Printf("STALE        %s\n", p)
			}
			for _, p := range uncovered {
				stdio.Printf("UNCOVERED    %s\n", p)
			}
			stdio.Printf("reindex --check: %d stale, %d uncovered, %d without markers\n",
				len(stale), len(uncovered), len(skipped))
		}
		if len(stale) > 0 || len(uncovered) > 0 {
			return nil, okferr.WithResult(okferr.Drift, "", result)
		}
	}
	if asJSON {
		return result, nil
	}
	for _, p := range changed {
		stdio.Printf("updated       %s\n", p)
	}
	for _, p := range skipped {
		stdio.Printf("skipped (no markers)  %s\n", p)
	}
	stdio.Printf("reindex: %d updated, %d skipped\n", len(changed), len(skipped))
	return nil, nil
}
