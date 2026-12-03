package tagwrite

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/diffs"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
	"nas/volume1/data/git/okf-tools/go/internal/yamlpatch"
)

// versionStep is the registration of the step `version`. The decision needs every file of a bundle,
// so it runs once after the file loop (planVersions), not per file.
func (m *migrateRun) versionStep(*migrateFile) ([]yamlpatch.Edit, error) { return nil, nil }

// rewrites is whether this run rewrites the fallbacks of the step away.
func (m *migrateRun) rewrites(name string) bool { return m.versionOnly || m.stepSelected(name) }

func (m *migrateRun) stepSelected(name string) bool {
	return slices.ContainsFunc(m.steps, func(s migrateStep) bool { return s.name == name })
}

// planVersions is the step `version` (D78): a bundle whose files need no legacy fallback and hold no
// `ambiguous` link declares `okf_version: "0.3"` in its root index.md; otherwise the declared version
// stays and a finding `version-blocked` names each blocker. A fallback counts as used when a step of
// this run does not rewrite it away: the steps `links` and `paths` rewrite theirs, so `--step version`
// alone sees them all and plans no link or path change. A bundle that declares 0.3 or later, and a
// bundle only partly in scope (target below its root) plan nothing, the latter with a finding `version-skipped`. candidates are the files of the
// run; a bundle's root index.md must be one of them.
func (m *migrateRun) planVersions(candidates []string, target string) error {
	byBundle := map[string][]string{}
	var order []okflink.Bundle
	for _, ap := range candidates {
		b, ok := m.layout.BundleOf(ap)
		if !ok {
			continue
		}
		if _, seen := byBundle[b.Root]; !seen {
			order = append(order, b)
		}
		byBundle[b.Root] = append(byBundle[b.Root], ap)
	}
	for _, b := range order {
		if !b.Legacy {
			continue
		}
		if !m.wholeBundleInScope(b, target) {
			m.finding(relPath(m.root, filepath.Join(b.Root, "index.md")), "version", "version-skipped",
				keepsVersion(b)+": bundle not fully in scope")
			continue
		}
		if err := m.planVersion(b, byBundle[b.Root]); err != nil {
			return err
		}
	}
	return nil
}

// wholeBundleInScope is whether the target (a bundle, or the whole catalogue when empty) covers all of b.
func (m *migrateRun) wholeBundleInScope(b okflink.Bundle, target string) bool {
	t := strings.Trim(filepath.ToSlash(filepath.Clean(target)), "/")
	return t == "" || t == "." || (!m.mounted && m.layout.Kind() == okflink.Catalogue && t == b.Name)
}

func (m *migrateRun) planVersion(b okflink.Bundle, files []string) error {
	indexAbs := filepath.Join(b.Root, "index.md")
	indexPath := relPath(m.root, indexAbs)
	if !slices.Contains(files, indexAbs) {
		return nil // no root index in the run (none, read-only or git-ignored)
	}
	var blockers []string
	for _, ap := range files {
		text, ok, err := catalogue.ReadFileVerbatim(ap)
		if err != nil {
			return err
		}
		if ok {
			blockers = append(blockers, m.versionBlockers(ap, relPath(m.root, ap), text)...)
		} else {
			blockers = append(blockers, relPath(m.root, ap)+": not valid UTF-8, links not migrated")
		}
	}
	text, ok, err := catalogue.ReadFileVerbatim(indexAbs)
	if err != nil || !ok {
		return err
	}
	doc := frontmatter.Read(text)
	switch {
	case doc.Head == "" || doc.Err != "":
		blockers = append(blockers, "the root index.md has no readable frontmatter to hold okf_version")
	}
	if len(blockers) > 0 {
		m.finding(indexPath, "version", "version-blocked", keepsVersion(b)+": "+strings.Join(blockers, "; "))
		return nil
	}
	// the root index as the other steps leave it
	cur := text
	at := slices.IndexFunc(m.plan, func(e diffs.PlanEntry) bool { return e.Path == indexPath })
	if at >= 0 {
		cur = *m.plan[at].New
	}
	bumped, err := yamlpatch.Apply(cur, yamlpatch.SetValue("okf_version", yamlpatch.Str("0.3")))
	if err != nil {
		return patchError(indexPath, err)
	}
	if bumped == cur {
		return nil
	}
	if at >= 0 {
		m.plan[at] = planEntry(indexPath, text, bumped)
	} else {
		m.plan = append(m.plan, planEntry(indexPath, text, bumped))
	}
	m.changed["version"]++
	m.bumped[indexPath] = true
	return nil
}

// keepsVersion is the start of a version finding: the bundle and the version it keeps.
func keepsVersion(b okflink.Bundle) string {
	if !b.Declared {
		return b.Name + " declares no okf_version"
	}
	return b.Name + " keeps okf_version " + quoteValue(b.Version)
}

// versionBlockers are the reasons file ap keeps its bundle at its declared version: an `ambiguous`
// body link, and a legacy fallback (a body link or path field that only the legacy reading resolves) that
// no selected step rewrites.
func (m *migrateRun) versionBlockers(ap, path, text string) []string {
	var out []string
	doc := frontmatter.Read(text)
	if doc.Err != "" || doc.Unclosed { // file() plans nothing for it: its links and paths are not migrated
		out = append(out, path+": unreadable frontmatter, links not migrated")
	}
	for _, l := range m.scanLinks(ap, doc.Body) {
		switch {
		case l.Kind == "ambiguous":
			out = append(out, path+": ambiguous link "+l.Target)
		case l.Kind == "unresolvable" && m.layout.Kind() != okflink.Catalogue:
			out = append(out, path+": link "+l.Target+" cannot be read without the catalogue (--mount)")
		case l.Fallback && !m.rewrites("links"):
			out = append(out, path+": link "+l.Target+" resolves only through the legacy catalogue reading")
		}
	}
	if doc.Err != "" || doc.Head == "" || m.rewrites("paths") {
		return out
	}
	bundle, _ := m.layout.BundleOf(ap)
	rootIndex := filepath.Base(ap) == "index.md" && filepath.Dir(ap) == bundle.Root
	for _, pf := range spec.PathFields(doc.Root, rootIndex) {
		if m.layout.Resolve(ap, pf.Value.Value, okflink.PathField).Fallback != okflink.NoFallback {
			out = append(out, path+": "+pf.Label+" "+quoteValue(pf.Value.Value)+" resolves only through the legacy reading")
		}
	}
	return out
}

// AnyVersionBump is whether a plain `okf migrate` of root moves the bundle of one of indexes (root
// index.md paths relative to root) to 0.3. A legacy bundle it does not move stays: a blocker holds
// it, or nothing of it is in the run. Each bundle is planned alone as versionOnly, until one bumps,
// so the cost follows the bundles asked about. It writes nothing.
func AnyVersionBump(root, mount string, indexes []string) (bool, error) {
	root, err := filepath.Abs(root) // the walk yields absolute paths: a relative root would misplace every relative path
	if err != nil {
		return false, err
	}
	steps, err := selectSteps([]string{"version"})
	if err != nil {
		return false, err
	}
	for _, index := range indexes {
		target := path.Dir(index) // the bundle; a mounted source or a bundle root is planned whole
		if mount != "" || target == "." {
			target = ""
		}
		m, err := planMigrate(root, target, mount, steps, migrateRules{}, true)
		if err != nil || len(m.bumped) > 0 {
			return err == nil, err
		}
		if target == "" {
			break
		}
	}
	return false, nil
}
