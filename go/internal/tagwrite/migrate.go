package tagwrite

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/complete"
	"github.com/rierek/okf-cli/go/internal/diffs"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/okflink"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/textout"
	"github.com/rierek/okf-cli/go/internal/yamlpatch"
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
	what string // what the step changes, one phrase for the step table of the text report
	plan func(m *migrateRun, f *migrateFile) ([]yamlpatch.Edit, error)
}

// migrateSteps is the fixed migrate step order. `okf migrate` runs every step in this order;
// --step narrows the run to the named ones, still in this order. A step is added here, at its place.
var migrateSteps = []migrateStep{
	{"status", "status values to their spec 0.3 decision", (*migrateRun).statusStep},
	{"sources", "citation sections of the body into `sources`", (*migrateRun).sourcesStep},
	{"links", "links to the spec 0.3 form", (*migrateRun).linksStep},
	{"paths", "path fields to the form of spec 0.3", (*migrateRun).pathsStep},
	{"reserved", "frontmatter off index.md of subdirectories and log.md", (*migrateRun).reservedStep},
	{"tags", "comma-separated `tags` into a list", (*migrateRun).tagsStep},
	{"timestamp", "`timestamp` into `generated: {by, at}`", (*migrateRun).timestampStep},
	{"version", "`okf_version` of the bundle to 0.3", (*migrateRun).versionStep},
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
			{Flags: []string{"--actor"}, Dest: "actors", Action: cli.Append, Metavar: []string{"RULE"},
				Help: "<selector>[,<selector>…]=<actor>: the actor of `generated.by` for the files the selectors name; " +
					"repeatable. A selector is * or a type, each optionally with @topics or @archive. Most specific wins: " +
					"<Type>@archive, *@archive, <Type>@topics, <Type>, *@topics, *. Without a rule a file with `timestamp` stays"},
			{Flags: []string{"--verified"}, Dest: "verified", Action: cli.Append, Metavar: []string{"RULE"},
				Help: "<selector>[,<selector>…]=<actor>: also append {by: <actor>, at: <timestamp>} to `verified` for the files " +
					"whose most specific selector (of --actor and --verified) is named here; no other file gets a `verified` event. " +
					"A `human:` actor confirms every selected file as human-reviewed; the preview lists each one as `verified <path>`"},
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
	text     string // the stored text of the file
	strip    bool   // the step reserved removes the frontmatter block
}

// migrateRun is the plan of one `migrate` run (Python _plan): the new texts, the findings, how many
// files each step changes and how many concepts hold each old status value.
type migrateRun struct {
	root        string
	rules       migrateRules
	verified    []migrateVerified // the `verified` events the run appends, one per file
	topicRoots  map[string]bool   // bundle root to: topics/ is a topic root
	layout      *okflink.Layout
	steps       []migrateStep
	mounted     bool // the root is a hull source read as a bundle of a catalogue (--mount)
	plan        []diffs.PlanEntry
	findings    []migrateFinding
	changed     map[string]int
	counts      map[string]int
	readOnly    []okflink.ReadOnlyCount
	blocking    []migrateFinding // planned files git could not restore: they refuse --apply
	versionOnly bool             // see planMigrate
	bumped      map[string]bool  // root index.md paths whose bundle the step version moves to 0.3
}

// planMigrate is Python _plan over the §3.2 file set: every .md file of every own bundle under the
// target (reserved files and non-concepts included), the edits of the selected steps applied to the
// stored text in memory, one change per file. A file in a read-only bundle (external or a published
// copy) is left out and counted. A file whose edits the writer refuses ends the run before
// anything is written. versionOnly plans the step version alone as a full run would leave it: the
// steps links and paths count as selected (they rewrite every fallback away), but no file is planned.
func planMigrate(root, target, mount string, steps []migrateStep, rules migrateRules, versionOnly bool) (*migrateRun, error) {
	layout, err := openMigrateLayout(root, mount)
	if err != nil {
		return nil, err
	}
	// A mounted source is written under its own root only: the mount target is where its copy lies,
	// and that copy being published or external is no reason to refuse the source.
	if target != "" && mount == "" && !versionOnly { // a read-only bundle plans nothing: its files are left out below
		if err := layout.RefuseWrite(catalogue.Join(root, target)); err != nil {
			return nil, err
		}
	}
	m := &migrateRun{root: root, rules: rules, topicRoots: map[string]bool{}, layout: layout, steps: steps,
		mounted: mount != "", versionOnly: versionOnly, changed: map[string]int{}, counts: map[string]int{}, bumped: map[string]bool{}}
	scopes, err := migrateScopes(root, target, mount != "")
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
		if versionOnly {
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
	return m, nil
}

// file plans one file: the selected steps in order, all in one Apply. A file that is not UTF-8 (finding
// `not-utf-8`) or has no readable frontmatter (`unreadable-frontmatter`, an unclosed block included) is
// left as it is.
func (m *migrateRun) file(ap string) error {
	text, ok, err := catalogue.ReadFileVerbatim(ap)
	if err != nil {
		return err
	}
	if !ok {
		m.finding(relPath(m.root, ap), "frontmatter", "not-utf-8", "the file is not valid UTF-8; it is left unchanged")
		return nil
	}
	doc := frontmatter.Read(text)
	if doc.Err != "" || doc.Unclosed { // no step reads it: say so, so a leftover is never silent
		reason := "frontmatter does not parse (" + doc.Err + ")"
		if doc.Unclosed {
			reason = "the closing `---` line is missing"
		}
		m.finding(relPath(m.root, ap), "frontmatter", "unreadable-frontmatter", reason+"; the file is left unchanged")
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
	f := &migrateFile{ap: ap, path: relPath(m.root, ap), data: doc.Root, body: doc.Body, text: text}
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
		// The paths step runs over what this step writes: each resource is checked as the run after
		// the apply would check it (findings), and one only the legacy reading resolves is written in
		// the 0.3 form at once.
		items := make([]yamlpatch.Value, len(entries))
		for i, e := range entries {
			resource := e.resource
			if m.stepSelected("paths") && pathFieldText(resource) {
				if newRaw, ok := m.checkPathValue(f, fmt.Sprintf("sources[%d].resource", i), resource); ok {
					resource = newRaw
				}
			}
			items[i] = e.value(resource)
		}
		put := yamlpatch.NewKey("sources", yamlpatch.List(items...))
		if frontmatter.Has(f.data, "sources") {
			put = yamlpatch.ReplaceKey("sources", "sources", yamlpatch.List(items...))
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
	rules, err := parseMigrateRules(a)
	if err != nil {
		return nil, err
	}
	m, err := planMigrate(root, target, a.String("mount"), steps, rules, false)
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
	next := ""
	switch {
	case apply:
		next = "okf check"
	case len(files) > 0 && len(m.blocking) == 0: // --apply refuses a blocked plan
		next = a.Rerun("--apply")
	}
	if a.JSON {
		if next != "" {
			envelope.Next(next)
		}
		stepData := make([]pyjson.Obj, len(steps))
		for i, s := range steps {
			stepData[i] = pyjson.O("step", s.name, "files", m.changed[s.name])
		}
		findings := make([]pyjson.Obj, len(m.findings))
		for i, u := range m.findings {
			findings[i] = pyjson.O("path", u.path, "step", u.step, "kind", u.kind, "detail", u.detail)
		}
		events := make([]pyjson.Obj, len(m.verified))
		for i, v := range m.verified {
			events[i] = pyjson.O("path", v.path, "by", v.by, "at", v.at)
		}
		return pyjson.O("applied", apply, "steps", stepData, "files", diffData(files), "verified", events, "findings", findings,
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
			fmt.Fprintf(w, "  %s -> %s (%s)\n", old, decision, textout.Plural(m.counts[old], "file", "files"))
		}
	}
	stepRows := make([][]string, len(steps))
	for i, s := range steps {
		stepRows[i] = []string{s.name, strconv.Itoa(m.changed[s.name]), s.what}
	}
	fmt.Fprint(w, textout.Table([]string{"Step", "Files", "Changes"}, stepRows))
	printDiffs(w, files)
	for _, v := range m.verified {
		fmt.Fprintf(w, "verified %s: by %s at %s\n", v.path, v.by, v.at)
	}
	for _, u := range m.findings {
		fmt.Fprintf(w, "finding %s [%s/%s]: %s\n", u.path, u.step, u.kind, u.detail)
	}
	for _, c := range m.readOnly {
		fmt.Fprintln(w, c.Text())
	}
	verb := "would migrate"
	if apply {
		verb = "migrated"
	}
	fmt.Fprintf(w, "migrate: %s %s, %s\n", verb, textout.Plural(len(files), "file", "files"), textout.Plural(len(m.findings), "finding", "findings"))
	if err := w.Flush(); err != nil {
		return nil, err
	}
	if next != "" {
		envelope.Next(next)
	}
	return nil, nil
}

// migrateScopes is the directories a run walks. A mounted source is one bundle, so with no target
// it is the root itself even when a `.okf.toml` there (a glossary register) would make
// ResolveScopes read its subdirectories as the bundles of a catalogue.
func migrateScopes(root, target string, mounted bool) ([]catalogue.Scope, error) {
	if norm := strings.Trim(filepath.ToSlash(filepath.Clean(target)), "/"); mounted && (norm == "." || norm == "") {
		abs, err := filepath.Abs(root)
		return []catalogue.Scope{{Bundle: filepath.Base(abs), Path: abs}}, err
	}
	return catalogue.ResolveScopes(root, target, false, false)
}

// openMigrateLayout is the layout of a run: the root's own, or with a mount the root, a single bundle,
// standing in the place of the bundle at mount of that bundle's catalogue (its parent directory). A
// mount that is no bundle directory of a catalogue is invalid_input before anything is planned.
func openMigrateLayout(root, mount string) (*okflink.Layout, error) {
	own, err := okflink.Open(root)
	if err != nil || mount == "" {
		return own, err
	}
	if own.IsCatalogue() {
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
	// --mount is for a source outside the catalogue: a root that is the mount or lies in its catalogue
	// would skip the read-only guard of the mounted bundle and write into a published copy.
	if insideCatalogue(root, kc) {
		return nil, okferr.Newf(okferr.InvalidInput, "--mount needs a source outside the catalogue %s, not %s", kc, root)
	}
	return okflink.OpenMounted(root, kc, filepath.Base(mount))
}
