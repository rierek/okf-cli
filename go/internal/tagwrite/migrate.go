package tagwrite

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/complete"
	"nas/volume1/data/git/okf-tools/go/internal/diffs"
	"nas/volume1/data/git/okf-tools/go/internal/envelope"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/history"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
	"nas/volume1/data/git/okf-tools/go/internal/yamlpatch"
)

// migrateStatus is the binding, complete per-value `status` decision (Python STATUS_MAP, D37).
var migrateStatus = map[string]string{
	"obsolete": "deprecated", "deleted": "deprecated", "archived": "deprecated",
	"accepted": "stable", "active": "stable", "passive": "stable", "stable": "stable",
	"todo": "draft", "planned": "draft", "in-bearbeitung": "draft", "experimental": "draft",
	"draft": "draft", "deprecated": "deprecated",
}

// migrateStep is one named part of `migrate`: its edits of one file, and the findings it reports.
type migrateStep struct {
	name string
	plan func(m *migrateRun, f *migrateFile) ([]yamlpatch.Edit, error)
}

// migrateSteps is the fixed migrate step order. `okf migrate` runs every step in this order;
// --step narrows the run to the named ones, still in this order. A step is added here, at its place.
var migrateSteps = []migrateStep{
	{"status", (*migrateRun).statusStep},
	{"sources", (*migrateRun).sourcesStep},
	{"links", (*migrateRun).linksStep},
	{"paths", (*migrateRun).pathsStep},
	{"reserved", (*migrateRun).reservedStep},
	{"tags", (*migrateRun).tagsStep},
	{"timestamp", (*migrateRun).timestampStep}, // replaced by the generated step of D74
	{"version", (*migrateRun).versionStep},
}

func migrateStepNames() []string {
	names := make([]string, len(migrateSteps))
	for i, s := range migrateSteps {
		names[i] = s.name
	}
	return names
}

// selectSteps is the steps a run executes: the named ones, or every step when none is named, in
// the fixed order. An unknown name is invalid_input and lists the known ones.
func selectSteps(named []string) ([]migrateStep, error) {
	known := migrateStepNames()
	for _, n := range named {
		if !slices.Contains(known, n) {
			return nil, okferr.Newf(okferr.InvalidInput, "unknown migrate step %s; known steps: %s",
				pytext.ReprStr(n), strings.Join(known, ", "))
		}
	}
	var out []migrateStep
	for _, s := range migrateSteps {
		if len(named) == 0 || slices.Contains(named, s.name) {
			out = append(out, s)
		}
	}
	return out, nil
}

// registerMigrate attaches `migrate` (Python add_migrate_parser) and the scope completer of its target.
func registerMigrate(app *cli.App) {
	app.Attach("migrate", cli.Spec{
		Args: []cli.Arg{
			{Dest: "target", Nargs: cli.Optional, Help: "<bundle> or <bundle>/<subdir> (default: whole catalogue)"},
			{Flags: []string{"--step"}, Dest: "steps", Action: cli.Append, Metavar: []string{"NAME"},
				Help: "run only this step; repeatable. Steps, in the order they run: " +
					strings.Join(migrateStepNames(), ", ") + " (default: all)"},
			{Flags: []string{"--mount"}, Metavar: []string{"PATH"},
				Help: "migrate the root, a single bundle, as the bundle at PATH of its catalogue: its own name, the sibling bundles and the catalogue config come from there; only files under --root are written"},
			{Flags: []string{"--apply"}, Action: cli.StoreTrue,
				Help: "write the previewed changes (default: dry-run preview only)"},
			cli.JSON(),
		},
		Handler: runMigrate,
	})
	complete.Attach([]string{"migrate"}, "target", complete.Scopes)
	complete.Attach([]string{"migrate"}, "mount", complete.Dirs)
}

// migrateFinding is one point of a file that a step cannot settle: {path, step, kind, detail}.
type migrateFinding struct{ path, step, kind, detail string }

// migrateFile is the file a step plans: its path, parsed frontmatter and body.
type migrateFile struct {
	ap, path string
	data     *yaml.Node
	body     string
	strip    bool // the step reserved removes the frontmatter block
}

// migrateRun is the plan of one `migrate` run (Python _plan): the new texts, the findings, how many
// files each step changes and how many concepts hold each old status value.
type migrateRun struct {
	root     string
	authors  map[string]string
	hist     *history.History
	layout   *okflink.Layout
	steps    []migrateStep
	mounted  bool // the root is a hull source read as a bundle of a catalogue (--mount)
	plan     []diffs.PlanEntry
	findings []migrateFinding
	changed  map[string]int
	counts   map[string]int
	readOnly []okflink.ReadOnlyCount
	blocking []migrateFinding // planned files git could not restore: they refuse --apply
}

// migrateAuthors is Python _author_table: the `git_authors` table of `.okf.toml` ({email: actor}).
// A table that is none, or a value that follows no actor convention, is invalid_input before any
// file is planned.
func migrateAuthors(root string) (map[string]string, error) {
	config, err := catalogue.LoadConfig(root)
	if err != nil {
		return nil, err
	}
	raw, present := config["git_authors"]
	if !present {
		return map[string]string{}, nil
	}
	table, ok := raw.(map[string]any)
	if !ok {
		return nil, okferr.New(okferr.InvalidInput, "git_authors in .okf.toml is not a table of email = actor")
	}
	authors := make(map[string]string, len(table))
	// ponytail: the first offender in key order is named, Python names the first in file order;
	// the TOML metadata of a second decode would give that order if it ever matters.
	for _, email := range slices.Sorted(maps.Keys(table)) {
		actor, _ := table[email].(string)
		if _, _, ok := spec.ParseActorText(actor); !ok {
			return nil, okferr.Newf(okferr.InvalidInput, "git_authors[%s] in .okf.toml is not an actor "+
				"(<scheme>:<id> or <producer>/<version>): %s", email, pytext.Repr(table[email]))
		}
		authors[email] = actor
	}
	return authors, nil
}

// planMigrate is Python _plan over the §3.2 file set: every .md file of every own bundle under the
// target (reserved files and non-concepts included), the edits of the selected steps applied to the
// stored text in memory, one change per file. A file in a read-only bundle (external or a published
// copy) is left out and counted. A file whose edits the writer refuses ends the run before
// anything is written.
func planMigrate(root, target, mount string, steps []migrateStep) (*migrateRun, error) {
	authors, err := migrateAuthors(root)
	if err != nil {
		return nil, err
	}
	layout, err := openMigrateLayout(root, mount)
	if err != nil {
		return nil, err
	}
	// A mounted source is written under its own root only: the mount target is where its copy lies,
	// and that copy being published or external is no reason to refuse the source.
	if target != "" && mount == "" {
		if err := layout.RefuseWrite(catalogue.Join(root, target)); err != nil {
			return nil, err
		}
	}
	m := &migrateRun{root: root, authors: authors, hist: history.New(root), layout: layout, steps: steps,
		mounted: mount != "", changed: map[string]int{}, counts: map[string]int{}}
	defer m.hist.Close()
	scopes, err := catalogue.ResolveScopes(root, target, false, false)
	if err != nil {
		return nil, err
	}
	var candidates []string
	for _, scope := range scopes {
		for ap := range catalogue.IterAllMd(scope.Path, false) {
			if r, ro := layout.ReadOnly(ap); ro && !m.mounted {
				m.readOnly = okflink.CountReadOnly(m.readOnly, r)
				continue
			}
			candidates = append(candidates, ap)
		}
	}
	ignored, err := ignoredFiles(root, candidates)
	if err != nil {
		return nil, err
	}
	for _, ap := range candidates {
		if p := relPath(root, ap); ignored[p] {
			m.finding(p, "git", gitIgnored, "ignored by git: left out of the plan")
			continue
		}
		if err := m.file(ap); err != nil {
			return nil, err
		}
	}
	if m.stepSelected("version") {
		kept := slices.DeleteFunc(slices.Clone(candidates), func(ap string) bool { return ignored[relPath(root, ap)] })
		if err := m.planVersions(kept, target); err != nil {
			return nil, err
		}
	}
	planned := make([]string, len(m.plan))
	for i, e := range m.plan {
		planned[i] = e.Path
	}
	if m.blocking, err = unrestorable(root, planned); err != nil {
		return nil, err
	}
	m.findings = append(m.findings, m.blocking...)
	for _, note := range m.hist.Notes() {
		envelope.Note(note)
	}
	return m, nil
}

// file plans one file: the selected steps in order, all in one Apply. A file that is not UTF-8 or
// has no readable frontmatter is skipped.
func (m *migrateRun) file(ap string) error {
	text, ok, err := catalogue.ReadFileVerbatim(ap)
	if err != nil || !ok {
		return err
	}
	doc := frontmatter.Read(text)
	if doc.Err != "" {
		return nil
	}
	if doc.Head == "" { // no frontmatter: only the links of the body migrate
		if m.linksSelected() {
			if migrated := m.linkText(ap, relPath(m.root, ap), text); migrated != text {
				m.plan = append(m.plan, planEntry(relPath(m.root, ap), text, migrated))
			}
		}
		return nil
	}
	f := &migrateFile{ap: ap, path: relPath(m.root, ap), data: doc.Root, body: doc.Body}
	var edits []yamlpatch.Edit
	for _, s := range m.steps {
		stepEdits, err := s.plan(m, f)
		if err != nil {
			return err
		}
		if len(stepEdits) > 0 {
			m.changed[s.name]++
		}
		edits = append(edits, stepEdits...)
	}
	migrated := text
	if len(edits) > 0 {
		if migrated, err = yamlpatch.Apply(text, edits...); err != nil {
			return patchError(f.path, err)
		}
	}
	switch {
	case !f.strip:
	case len(edits) > 0: // an edit of another step would be lost with the block
		m.finding(f.path, "reserved", "reserved-conflict", "frontmatter is empty or holds only okf_version, but another step edits the file: run --step reserved alone")
	default:
		migrated = dropFrontmatter(text)
		m.changed["reserved"]++
	}
	if m.linksSelected() {
		migrated = m.linkText(ap, f.path, migrated)
	}
	if migrated == text {
		return nil
	}
	m.plan = append(m.plan, planEntry(f.path, text, migrated))
	return nil
}

func (m *migrateRun) finding(path, step, kind, detail string) {
	m.findings = append(m.findings, migrateFinding{path, step, kind, detail})
}

// statusStep counts the status value and sets it to its D37 decision; a value with none is a
// finding. A value that is no str (Python isinstance) is counted and reported under its repr.
func (m *migrateRun) statusStep(f *migrateFile) ([]yamlpatch.Edit, error) {
	n := frontmatter.Lookup(f.data, "status")
	if n == nil {
		return nil, nil
	}
	key, shown, decision, decided := "", "", "", false
	if migrateIsStr(n) {
		key = frontmatter.Deref(n).Value
		shown = pytext.ReprStr(key)
		decision, decided = migrateStatus[key]
	} else {
		key = migrateRepr(n)
		shown = key
	}
	m.counts[key]++
	switch {
	case !decided:
		m.finding(f.path, "status", "no-decision", "no recorded decision for status value "+shown)
	case decision != key:
		return []yamlpatch.Edit{yamlpatch.SetValue("status", yamlpatch.Str(decision))}, nil
	}
	return nil, nil
}

// timestampStep replaces `timestamp` by `generated {by, at}` from the last body-changing commit (OKF
// D18), or deletes it when `generated` exists; without a usable commit the field is a finding.
func (m *migrateRun) timestampStep(f *migrateFile) ([]yamlpatch.Edit, error) {
	switch {
	case !frontmatter.Has(f.data, "timestamp"):
		return nil, nil
	case frontmatter.Has(f.data, "generated"):
		return []yamlpatch.Edit{yamlpatch.DeleteKey("timestamp")}, nil
	}
	commit, err := m.hist.LastBodyCommit(f.ap, false)
	if err != nil {
		return nil, err
	}
	if commit == nil {
		m.finding(f.path, "timestamp", "no-commit", "no body-changing commit found in git history")
		return nil, nil
	}
	by := m.authors[commit.Email]
	if by == "" {
		local, _, _ := strings.Cut(commit.Email, "@")
		by = "human:" + local
	}
	if _, _, ok := spec.ParseActorText(by); !ok {
		m.finding(f.path, "timestamp", "no-actor", "author email "+pytext.ReprStr(commit.Email)+
			" maps to no actor; add it to git_authors")
		return nil, nil
	}
	at := yamlpatch.Str(spec.Isoformat(commit.Time))
	return []yamlpatch.Edit{yamlpatch.ReplaceKey("timestamp", "generated",
		yamlpatch.Map("by", yamlpatch.Str(by), "at", at))}, nil
}

// sourcesStep moves the citation sections of the body into `sources` (D24). A `sources` that is
// there but falsy is replaced in place, as Python's assignment does; a truthy one is a finding.
func (m *migrateRun) sourcesStep(f *migrateFile) ([]yamlpatch.Edit, error) {
	newBody, entries, reason := citationSources(f.body)
	switch {
	case reason != "":
		m.finding(f.path, "sources", "not-mechanical", reason)
	case len(entries) == 0:
	case migrateTruthy(frontmatter.Lookup(f.data, "sources")):
		m.finding(f.path, "sources", "has-sources", "concept already carries sources; rework the citation section by hand")
	default:
		put := yamlpatch.NewKey("sources", yamlpatch.List(entries...))
		if frontmatter.Has(f.data, "sources") {
			put = yamlpatch.ReplaceKey("sources", "sources", yamlpatch.List(entries...))
		}
		return []yamlpatch.Edit{put, yamlpatch.SetBody(newBody)}, nil
	}
	return nil, nil
}

// runMigrate is Python cmd_migrate: the dry-run preview, or with --apply the writing of exactly
// that plan.
func runMigrate(root string, a *cli.Args) (any, error) {
	steps, err := selectSteps(a.Strings("steps"))
	if err != nil {
		return nil, err
	}
	target := a.String("target")
	if target != "" {
		if err := catalogue.RequireBundleDir(root, target); err != nil {
			return nil, err
		}
	}
	m, err := planMigrate(root, target, a.String("mount"), steps)
	if err != nil {
		return nil, err
	}
	files := diffs.UnifiedDiffs(m.plan, nil)
	apply := a.Bool("apply")
	if apply && len(m.blocking) > 0 {
		return nil, refuseApply(root, m.blocking)
	}
	if apply {
		if err := diffs.WritePlan(root, m.plan); err != nil {
			return nil, err
		}
	}
	olds := slices.Sorted(maps.Keys(m.counts))
	mapping := make([]pyjson.Obj, len(olds))
	for i, old := range olds {
		var decision any
		if d, ok := migrateStatus[old]; ok {
			decision = d
		}
		mapping[i] = pyjson.O("old", old, "new", decision, "count", m.counts[old])
	}
	if a.JSON {
		stepData := make([]pyjson.Obj, len(steps))
		for i, s := range steps {
			stepData[i] = pyjson.O("step", s.name, "files", m.changed[s.name])
		}
		findings := make([]pyjson.Obj, len(m.findings))
		for i, u := range m.findings {
			findings[i] = pyjson.O("path", u.path, "step", u.step, "kind", u.kind, "detail", u.detail)
		}
		return pyjson.O("applied", apply, "steps", stepData, "files", diffData(files), "findings", findings,
			"status_mapping", mapping, "read_only", okflink.ReadOnlyData(m.readOnly)), nil
	}
	w := newOut()
	defer w.Flush()
	if len(mapping) > 0 {
		fmt.Fprintln(w, "status mapping:")
		for _, old := range olds {
			decision := "(no decision)"
			if d, ok := migrateStatus[old]; ok {
				decision = d
			}
			fmt.Fprintf(w, "  %s -> %s (%d file(s))\n", old, decision, m.counts[old])
		}
	}
	for _, s := range steps {
		fmt.Fprintf(w, "step %s: %d file(s)\n", s.name, m.changed[s.name])
	}
	printDiffs(w, files)
	for _, u := range m.findings {
		fmt.Fprintf(w, "finding %s [%s/%s]: %s\n", u.path, u.step, u.kind, u.detail)
	}
	for _, c := range m.readOnly {
		fmt.Fprintln(w, c.Text())
	}
	verb, tail := "would migrate", "; dry-run: re-run with --apply"
	if apply {
		verb, tail = "migrated", ""
	}
	fmt.Fprintf(w, "migrate: %s %d file(s), %d finding(s)%s\n", verb, len(files), len(m.findings), tail)
	return nil, nil
}

// openMigrateLayout is the layout of a run: the root's own, or with a mount the root, a single bundle,
// standing in the place of the bundle at mount of that bundle's catalogue (its parent directory). A
// mount that is no bundle directory of a catalogue is invalid_input before anything is planned.
func openMigrateLayout(root, mount string) (*okflink.Layout, error) {
	own, err := okflink.Open(root)
	if err != nil || mount == "" {
		return own, err
	}
	if own.Kind() == okflink.Catalogue {
		return nil, okferr.Newf(okferr.InvalidInput, "--mount needs a root that is a single bundle, not a catalogue: %s", root)
	}
	if mount, err = filepath.Abs(mount); err != nil {
		return nil, err
	}
	kc := filepath.Dir(mount)
	if !catalogue.HasMarker(kc) || !catalogue.RealFS.IsDir(mount) || !catalogue.IsBundleDir(filepath.Base(mount)) {
		return nil, okferr.Newf(okferr.InvalidInput, "--mount %s names no bundle directory of a catalogue (%s needs a catalogue marker and %s must be a bundle directory)",
			mount, kc, filepath.Base(mount))
	}
	return okflink.OpenMounted(root, kc, filepath.Base(mount))
}
