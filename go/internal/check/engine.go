package check

import (
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/ctxfile"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/history"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
	"nas/volume1/data/git/okf-tools/go/internal/wikisync"
)

// runState is what one run shares between its files: the registries, the lazily built indexes, the
// clock and the git history handle.
type runState struct {
	typesSet, tagsSet map[string]bool // nil: the registry file is missing
	wlChecked         map[string]bool
	wlIndex           wikisync.BasenameIndex
	canonIndex        func() (wikisync.CanonIndex, error)
	now               time.Time
	layout            *okflink.Layout
	history           *history.History
}

// fileCtx is the context every file rule reads (Python gather_file_context): one concept file of
// one bundle, read and split once.
type fileCtx struct {
	root, bundle, ap, rel, fn string
	text, body                string
	fm                        *yaml.Node // the root mapping, nil without readable frontmatter
	fmError                   string     // why the block does not read ("" when it does or is absent)
	dupKey                    string     // the key the block repeats, "" when none
	hasFM                     bool
	isReserved                bool
	isConcept                 bool   // §3.2: a non-reserved .md with a frontmatter mapping and a non-empty string type
	bundleRoot                string // the root of the bundle the file lies in
	info                      bundleInfo
	run                       *runState

	ctxFindings []ctxfile.CtxFinding
	ctxLoaded   bool
	sync        []syncRecord
	syncLoaded  bool
}

// bundleInfo is what the engine knows of the bundle a rule runs on: the declared okf_version, whether
// the bundle counts as legacy (0.2 or older, undeclared or not a version), and the profile. The
// local profile (a catalogue root, a bundle that is not external) is the only one that runs kc/ rules;
// okf/ rules run in every profile.
type bundleInfo struct {
	Version          string
	Declared, Legacy bool
	LocalProfile     bool
	Known            bool // the scope lies in a bundle of the layout; else Version and Legacy mean nothing
}

// bundleCtx is what a bundle rule reads: the bundle label, the bundle root and the directory scanned.
type bundleCtx struct {
	root, bundle, bundleRoot, bp string
	info                         bundleInfo
}

func gatherFileContext(root, bundle, ap string, run *runState) (*fileCtx, error) {
	text, err := catalogue.ReadFile(ap)
	if err != nil {
		return nil, err
	}
	doc := frontmatter.Read(text)
	rel, err := filepath.Rel(root, ap)
	if err != nil {
		rel = ap
	}
	fn := filepath.Base(ap)
	fmError := doc.Err
	if doc.Unclosed {
		fmError = "the closing `---` line is missing"
	}
	return &fileCtx{
		root: root, bundle: bundle, ap: ap, rel: filepath.ToSlash(rel), fn: fn,
		text: text, body: doc.Body, fm: doc.Data(), fmError: fmError, dupKey: doc.DuplicateKey,
		hasFM: doc.Data() != nil, isReserved: catalogue.IsReserved(fn),
		isConcept: catalogue.IsConcept(fn, doc.Data()), run: run,
	}, nil
}

// RunChecks is Python run_checks: every rule of the registry over target (a bundle or
// `<bundle>/<subdir>`, "" for the whole catalogue). typesSource overrides the TYPES.md of the
// root; absent (nil) it falls back to the `types_source` key of `.okf.toml`, then to
// `<root>/TYPES.md`. The findings come in engine order: per bundle, per file in walk order with the
// rules in registry order, then the bundle rules; each severity is the one of its rule.
//
// The engine builds the canon index and the wikilink basename index only when a file or bundle in
// scope needs them: an unconfigured catalogue, or a scan of a bundle that did not opt in, pays
// nothing. A reason the drift check could not run is announced once as a call note.
func RunChecks(root, target string, typesSource *string) ([]Finding, error) {
	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	root = layout.Root() // absolute, like the bundle roots the scopes are matched against
	scopes, err := checkScopes(root, target, layout)
	if err != nil {
		return nil, err
	}
	return runChecks(layout, root, root, scopes, typesSource)
}

// RunMountedChecks is RunChecks for a source that is a bundle of a catalogue it does not lie in (a
// hull source): the catalogue is the parent directory of mount, the bundle is called like mount, and
// the source stands in its place. The catalogue profile, its TYPES.md, TAGS.md and `.okf.toml` and the
// links to its sibling bundles apply; finding paths are relative to the source.
func RunMountedChecks(source, mount, target string, typesSource *string) ([]Finding, error) {
	own, err := okflink.Open(source)
	if err != nil {
		return nil, err
	}
	if own.Kind() == okflink.Catalogue {
		return nil, okferr.Newf(okferr.InvalidInput, "--mount needs a root that is a single bundle, not a catalogue: %s", source)
	}
	mount, err = filepath.Abs(mount)
	if err != nil {
		return nil, err
	}
	if kc := filepath.Dir(mount); !catalogue.HasMarker(kc) {
		return nil, okferr.Newf(okferr.InvalidInput, "--mount %s: %s carries no catalogue marker (.okf.toml or SPEC.md+TYPES.md)", mount, kc)
	}
	layout, err := okflink.OpenMounted(source, filepath.Dir(mount), filepath.Base(mount))
	if err != nil {
		return nil, err
	}
	scope := catalogue.Scope{Bundle: filepath.Base(mount), Path: own.Root()}
	if target != "" {
		scope.Path = catalogue.Join(own.Root(), filepath.Clean(target))
	}
	return runChecks(layout, own.Root(), layout.Root(), []catalogue.Scope{scope}, typesSource)
}

// runChecks runs every rule over the scopes of layout. fileRoot is what finding paths are relative to
// and the git root of the drift check; catRoot is the catalogue whose configuration, types, tags and
// indexes apply (the same directory unless the source is mounted).
func runChecks(layout *okflink.Layout, fileRoot, catRoot string, scopes []catalogue.Scope, typesSource *string) ([]Finding, error) {
	config, err := catalogue.LoadConfig(catRoot)
	if err != nil {
		return nil, err
	}
	source := ""
	if typesSource != nil {
		source = *typesSource
	} else if s, ok := config["types_source"].(string); ok {
		source = s
	}
	run := &runState{now: spec.Utcnow(), layout: layout}
	if run.typesSet, err = catalogue.LoadTypes(catRoot, source); err != nil {
		return nil, err
	}
	if run.tagsSet, err = catalogue.LoadTags(catRoot, ""); err != nil {
		return nil, err
	}
	// The basename index costs a full catalogue walk, so it is built only when a bundle in THIS RUN'S
	// scope has opted in.
	inScope := map[string]bool{}
	for _, sc := range scopes {
		inScope[pytext.Lower(sc.Bundle)] = true
	}
	run.wlChecked = map[string]bool{}
	for b := range wikisync.CheckedBundles(config, catRoot) {
		if inScope[b] {
			run.wlChecked[b] = true
		}
	}
	if len(run.wlChecked) > 0 {
		if run.wlIndex, err = wikisync.BuildBasenameIndex(catRoot); err != nil {
			return nil, err
		}
	}
	var canon wikisync.CanonIndex // the canon index is another full walk: built on first use
	run.canonIndex = func() (wikisync.CanonIndex, error) {
		if canon == nil {
			idx, err := wikisync.BuildCanonIndex(catRoot)
			if err != nil {
				return nil, err
			}
			canon = idx
		}
		return canon, nil
	}
	run.history = history.New(fileRoot)
	findings, err := runScopes(fileRoot, layout, scopes, run)
	_ = run.history.Close() // ends the git processes; their error changes no finding
	if err != nil {
		return nil, err
	}
	for _, reason := range run.history.Notes() {
		envelope.Note("drift check skipped: " + reason)
	}
	return findings, nil
}

// checkScopes is the directories a check visits: the scopes of the catalogue, or the one bundle of
// a root that is a bundle itself (target is then a subdirectory of it).
func checkScopes(root, target string, layout *okflink.Layout) ([]catalogue.Scope, error) {
	if layout.Kind() == okflink.Catalogue {
		return catalogue.ResolveScopes(root, target, false, false)
	}
	path := root
	if target != "" {
		path = catalogue.Join(root, filepath.Clean(target))
	}
	return []catalogue.Scope{{Bundle: layout.Bundles()[0].Name, Path: path}}, nil
}

// infoOf is the root and the context of the bundle a scope lies in, found by its path (a target
// `_archive/<name>` or `<bundle>/<subdir>` belongs to the bundle that holds it). A scope in no bundle
// of the layout is not Known and has no declared version.
func infoOf(root string, layout *okflink.Layout, sc catalogue.Scope) (string, bundleInfo) {
	local := layout.Kind() == okflink.Catalogue
	b, ok := layout.BundleOf(sc.Path)
	if !ok {
		return root, bundleInfo{LocalProfile: local}
	}
	return b.Root, bundleInfoOf(layout, b)
}

// bundleInfoOf is the context of the bundle b of the layout.
func bundleInfoOf(layout *okflink.Layout, b okflink.Bundle) bundleInfo {
	return bundleInfo{b.Version, b.Declared, b.Legacy, layout.Kind() == okflink.Catalogue && !b.External, true}
}

// isStaged reports a file below a `_`-prefixed directory or an `assets` directory of its bundle: the
// okf/ rules read it, the kc/ rules do not.
func isStaged(bundleRoot, ap string) bool {
	rel, err := filepath.Rel(bundleRoot, filepath.Dir(ap))
	if err != nil {
		return false
	}
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if seg == "assets" || strings.HasPrefix(seg, "_") {
			return true
		}
	}
	return false
}

// runs reports whether rule r runs on a bundle with info: kc/ rules only in the local profile.
func (r *Rule) runs(info bundleInfo) bool {
	return info.LocalProfile || !strings.HasPrefix(r.ID, "kc/")
}

func runScopes(root string, layout *okflink.Layout, scopes []catalogue.Scope, run *runState) ([]Finding, error) {
	var findings []Finding
	for _, sc := range scopes {
		bundleRoot, info := infoOf(root, layout, sc)
		for ap := range catalogue.IterAllMd(sc.Path, false) {
			if strings.HasPrefix(filepath.Base(ap), ".") {
				continue
			}
			c, err := gatherFileContext(root, sc.Bundle, ap, run)
			if err != nil {
				return nil, err
			}
			fileInfo, fileRoot := info, bundleRoot
			if !info.Known { // a scope above the bundles (`_archive`): each file belongs to the bundle that holds it
				if b, ok := layout.BundleOf(ap); ok {
					fileInfo, fileRoot = bundleInfoOf(layout, b), b.Root
				}
			}
			c.info = fileInfo
			c.bundleRoot = fileRoot
			staged := isStaged(bundleRoot, ap)
			for i := range rules {
				r := &rules[i]
				if r.Scope != ScopeFile || !r.runs(fileInfo) || (staged && strings.HasPrefix(r.ID, "kc/")) ||
					(r.conceptOnly && !c.isConcept) {
					continue
				}
				msgs, err := r.file(c)
				if err != nil {
					return nil, err
				}
				for _, m := range msgs {
					findings = append(findings, Finding{r.ID, r.Severity, c.rel, m})
				}
			}
		}
		for i := range rules {
			r := &rules[i]
			if r.Scope != ScopeBundle || !r.runs(info) {
				continue
			}
			found, err := r.bundle(&bundleCtx{root, sc.Bundle, bundleRoot, sc.Path, info})
			if err != nil {
				return nil, err
			}
			for _, pm := range found {
				findings = append(findings, Finding{r.ID, r.Severity, pm.path, pm.message})
			}
		}
	}
	return findings, nil
}
