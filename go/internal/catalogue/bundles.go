package catalogue

import (
	"iter"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pytext"
)

// IsBundleDir is Python is_bundle_dir: the ctx directory and every directory whose name starts
// with neither `.` nor `_`.
func IsBundleDir(name string) bool {
	return name == CtxDir || (!strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_"))
}

// RequireBundleDir refuses a bundle argument that names no directory under root. The test is
// existence, deliberately not IsBundleDir: a `_`-prefixed directory is not a bundle for listing
// but is a real, printable directory.
func RequireBundleDir(root, bundle string) error {
	if !isDir(Join(root, filepath.Clean(bundle))) {
		return okferr.Newf(okferr.NotFound, "not a directory: %s", bundle)
	}
	return nil
}

// BundleDir is a bundle of a root: its name and its directory.
type BundleDir struct{ Name, Root string }

// ChildBundles is Python list_bundles: the bundle directories directly under dir, sorted. It is the
// directory scan only; the bundles of a root are TopBundles (D80), and the bundles of the archive
// mirror are the ChildBundles of `_archive`.
func ChildBundles(dir string) ([]BundleDir, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []BundleDir{}
	for _, e := range entries { // ReadDir is sorted by name
		if isDirEntry(dir, e) && IsBundleDir(e.Name()) {
			out = append(out, BundleDir{e.Name(), Join(dir, e.Name())})
		}
	}
	return out, nil
}

// BundleNames is the names of bundles.
func BundleNames(bundles []BundleDir) []string {
	names := make([]string, len(bundles))
	for i, b := range bundles {
		names[i] = b.Name
	}
	return names
}

// TopBundles is the bundles of a root per D80: with a catalogue marker its ChildBundles, without one
// the root itself as the one bundle, called like its directory. Every command that names bundles
// reads them here, so a root shows the same bundles in each.
func TopBundles(root string) ([]BundleDir, error) {
	if !HasMarker(root) && isDir(root) {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		return []BundleDir{{filepath.Base(abs), abs}}, nil
	}
	return ChildBundles(root)
}

// IDPrefix is what a concept id of bundle b carries in front of its bundle-relative id: `<name>/`
// for a bundle under root, nothing in single-bundle mode, where root is the bundle and an id
// resolves under root without a bundle segment (`okf read` and `okf list` print it so).
func IDPrefix(root string, b BundleDir) string {
	if abs, err := filepath.Abs(root); err == nil && abs == b.Root {
		return ""
	}
	return b.Name + "/"
}

// ListIndexableBundles is Python list_indexable_bundles: the narrower bundle set for index and
// search call sites only (build-index, the staleness counters, find's whole-catalogue scope). A
// `.okf.toml` `bundle` key names exactly one real bundle among many scaffolding directories; the
// set is that bundle, empty when it does not exist on disk. Without the key it is TopBundles.
// Never used for wikilink or crosslink resolution, `check` or any presentation surface.
func ListIndexableBundles(root string) ([]BundleDir, error) {
	return indexable(root, root, TopBundles)
}

// ListArchivedIndexable is ListIndexableBundles for the archive mirror `_archive` of the catalogue
// root: its ChildBundles, narrowed by the `bundle` key of the catalogue's `.okf.toml` (the mirror has
// no config of its own).
func ListArchivedIndexable(root string) ([]BundleDir, error) {
	return indexable(filepath.Join(root, "_archive"), root, ChildBundles)
}

func indexable(dir, configRoot string, list func(string) ([]BundleDir, error)) ([]BundleDir, error) {
	config, err := LoadConfig(configRoot)
	if err != nil {
		return nil, err
	}
	bundle, _ := config["bundle"].(string)
	if bundle == "" {
		return list(dir)
	}
	if isDir(filepath.Join(dir, bundle)) {
		return []BundleDir{{bundle, filepath.Join(dir, bundle)}}, nil
	}
	return []BundleDir{}, nil
}

// ListSearchBundles is Python list_search_bundles: every bundle with includeTopics, else the
// indexable ones.
func ListSearchBundles(root string, includeTopics bool) ([]BundleDir, error) {
	if includeTopics {
		return TopBundles(root)
	}
	return ListIndexableBundles(root)
}

// ListArchivedSearch is ListSearchBundles for the archive mirror.
func ListArchivedSearch(root string, includeTopics bool) ([]BundleDir, error) {
	if includeTopics {
		return ChildBundles(filepath.Join(root, "_archive"))
	}
	return ListArchivedIndexable(root)
}

// PruneWalkDirs is Python _prune_walk_dirs: the directories a walk descends into, without
// node_modules and dot-directories.
func PruneWalkDirs(dirnames []string) []string {
	out := make([]string, 0, len(dirnames))
	for _, d := range dirnames {
		if d != "node_modules" && !strings.HasPrefix(d, ".") {
			out = append(out, d)
		}
	}
	return out
}

// pruneConceptDirs is the directory filter of IterConcepts and IterAllMd (§3.2 rule 4): dot
// directories always; with pruneStaging also the `_`-prefixed staging directories and `assets`.
func pruneConceptDirs(dirnames []string, pruneStaging bool) []string {
	out := make([]string, 0, len(dirnames))
	for _, d := range dirnames {
		if strings.HasPrefix(d, ".") || (pruneStaging && (d == "assets" || strings.HasPrefix(d, "_"))) {
			continue
		}
		out = append(out, d)
	}
	return out
}

// InBundle is the §3.2 membership test of an absolute path: no segment below bundleRoot starts
// with `.`, and the real path lies inside the real bundle root, so a symbolic link that leaves the
// bundle is no member. A path that cannot be resolved is no member.
func InBundle(bundleRoot, abs string) bool {
	rel, ok := within(bundleRoot, abs)
	if !ok {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if strings.HasPrefix(seg, ".") && seg != "." {
			return false
		}
	}
	realRoot, err := filepath.EvalSymlinks(bundleRoot)
	if err != nil {
		return false
	}
	realAbs, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return false
	}
	_, ok = within(realRoot, realAbs)
	return ok
}

// within is the slash-separated path of abs below root, ok false when abs lies outside.
func within(root, abs string) (string, bool) {
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// IsConcept is the §3.2 concept test of a file: a `.md` name that is not reserved, a frontmatter
// mapping (nil when the file has none) and a `type` that is a string with text in it; an unquoted
// date is text, as it is for validate.py. The `type` is stripped on purpose: a blank type is no type
// here, while spec.Absent (§11.2) keeps "  " as a value.
func IsConcept(name string, fm *yaml.Node) bool {
	if !strings.HasSuffix(name, ".md") || IsReserved(name) {
		return false
	}
	typ := frontmatter.Lookup(fm, "type")
	tag := frontmatter.Tag(typ)
	return (tag == "!!str" || tag == "!!timestamp") && pytext.Strip(frontmatter.ScalarText(typ)) != ""
}

// leavesBundle reports a symbolic link that points out of the bundle bundlePath or nowhere (§3.2
// rule 5). A path that does not exist on disk leaves nothing: a planned file of a virtual tree.
func leavesBundle(bundlePath, ap string) bool {
	info, err := os.Lstat(ap)
	return err == nil && info.Mode()&os.ModeSymlink != 0 && !InBundle(bundlePath, ap)
}

// isConceptFile is IsConcept for the file ap in the bundle bundlePath: a dot file and a symbolic
// link that leaves the bundle are no concepts. A file that cannot be read counts as one, so the
// caller that reads it next reports the failure instead of the iterator hiding it.
func isConceptFile(bundlePath, ap, name string) bool {
	if strings.HasPrefix(name, ".") || leavesBundle(bundlePath, ap) {
		return false
	}
	text, err := ReadFile(ap)
	return err != nil || IsConcept(name, frontmatter.Read(text).Data())
}

// IterConcepts is the (concept id, absolute path) of every concept (IsConcept) under a bundle, in
// walk order (a directory's files before its subdirectories). Dot paths are skipped and so are
// symbolic links out of the bundle; with pruneStaging the `_`-prefixed staging directories and
// `assets` are pruned too (every read path; the tag-mutation writers pass false). Each file is read
// once for its frontmatter.
func IterConcepts(bundlePath string, pruneStaging bool) iter.Seq2[string, string] {
	return iterFiles(bundlePath, pruneStaging, isConceptFile)
}

// isUnparseableFile reports a non-reserved .md file whose frontmatter block does not parse: no
// concept, but a file a tag write verb must name when it leaves it alone.
func isUnparseableFile(bundlePath, ap, name string) bool {
	if !strings.HasSuffix(name, ".md") || IsReserved(name) || strings.HasPrefix(name, ".") || leavesBundle(bundlePath, ap) {
		return false
	}
	text, err := ReadFile(ap)
	if err != nil {
		return false
	}
	doc := frontmatter.Read(text)
	return doc.Head != "" && doc.Data() == nil
}

// IterConceptsOrUnparseable is IterConcepts plus the files with unparseable frontmatter, for the
// tag write verbs, which must name a file they leave alone.
func IterConceptsOrUnparseable(bundlePath string, pruneStaging bool) iter.Seq2[string, string] {
	return iterFiles(bundlePath, pruneStaging, func(bundlePath, ap, name string) bool {
		return isConceptFile(bundlePath, ap, name) || isUnparseableFile(bundlePath, ap, name)
	})
}

// iterFiles walks bundlePath and yields the (id, absolute path) of each file keep accepts.
func iterFiles(bundlePath string, pruneStaging bool, keep func(bundlePath, ap, name string) bool) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		stop := false
		SortedWalk(bundlePath, func(dirpath string, dirnames, filenames []string) []string {
			if stop {
				return nil
			}
			for _, fn := range filenames {
				ap := Join(dirpath, fn)
				if !keep(bundlePath, ap, fn) {
					continue
				}
				rel, err := filepath.Rel(bundlePath, ap)
				if err != nil {
					continue
				}
				if !yield(filepath.ToSlash(strings.TrimSuffix(rel, ".md")), ap) {
					stop = true
					return nil
				}
			}
			return pruneConceptDirs(dirnames, pruneStaging)
		})
	}
}

// IterAllMd is Python iter_all_md: the absolute path of every .md under a bundle, reserved files
// included, in walk order. Dot-directories are pruned, and with pruneStaging the `_`-prefixed
// staging directories and `assets`. A symbolic link that leaves the bundle is skipped.
func IterAllMd(bundlePath string, pruneStaging bool) iter.Seq[string] {
	return func(yield func(string) bool) {
		stop := false
		SortedWalk(bundlePath, func(dirpath string, dirnames, filenames []string) []string {
			if stop {
				return nil
			}
			for _, fn := range filenames {
				ap := Join(dirpath, fn)
				if !strings.HasSuffix(fn, ".md") || leavesBundle(bundlePath, ap) {
					continue
				}
				if !yield(ap) {
					stop = true
					return nil
				}
			}
			return pruneConceptDirs(dirnames, pruneStaging)
		})
	}
}

// Scope is one directory a scan visits: its bundle label (`_archive/<bundle>` for the archive
// mirror, "" for a path outside the root) and its path.
type Scope struct {
	Bundle string
	Path   string
}

// ResolveScopes is Python resolve_scopes: the (bundle, path) pairs for target (`<bundle>` or
// `<bundle>/<subdir>`), or every bundle of the catalogue when target is "". It is the one
// function the commands that traverse the catalogue share, so the answer does not depend on the
// caller. indexableOnly narrows the unscoped enumeration to ListIndexableBundles (find only; it
// must default to false). With includeArchive an unscoped call appends every bundle registered
// under `_archive/`, labelled `_archive/<bundle>`; a scoped call never appends the archive. It
// does not check that the target exists (RequireBundleDir does).
func ResolveScopes(root, target string, includeArchive, indexableOnly bool) ([]Scope, error) {
	all := func() ([]Scope, error) {
		list := TopBundles
		if indexableOnly {
			list = ListIndexableBundles
		}
		bundles, err := list(root)
		if err != nil {
			return nil, err
		}
		scopes := make([]Scope, len(bundles))
		for i, b := range bundles {
			scopes[i] = Scope{b.Name, b.Root}
		}
		return scopes, nil
	}
	var scopes []Scope
	var err error
	switch {
	case target != "" && filepath.IsAbs(target):
		// An absolute target addresses a directory directly; joining it to root would discard
		// root and rescope the scan onto a path that does not exist.
		tp := filepath.Clean(target)
		rel, relErr := filepath.Rel(root, tp)
		if relErr != nil || strings.HasPrefix(rel, "..") {
			return []Scope{{"", tp}}, nil
		}
		scopes = []Scope{{strings.SplitN(filepath.ToSlash(rel), "/", 2)[0], tp}}
	case target != "":
		// Normalised: an unnormalised `./a` would yield bundle "." and defeat every
		// bundle-name-keyed rule.
		norm := strings.Trim(filepath.ToSlash(filepath.Clean(target)), "/")
		if norm == "." || norm == "" {
			scopes, err = all()
		} else {
			scopes = []Scope{{strings.SplitN(norm, "/", 2)[0], filepath.Join(root, norm)}}
		}
	default:
		scopes, err = all()
	}
	if err != nil {
		return nil, err
	}
	if !includeArchive || target != "" {
		return scopes, nil // the archive is reached unscoped only
	}
	archiveRoot := filepath.Join(root, "_archive")
	if !isDir(archiveRoot) {
		return scopes, nil
	}
	list := ChildBundles
	if indexableOnly {
		list = func(dir string) ([]BundleDir, error) { return ListArchivedIndexable(root) }
	}
	archived, err := list(archiveRoot)
	if err != nil {
		return nil, err
	}
	for _, b := range archived {
		scopes = append(scopes, Scope{"_archive/" + b.Name, b.Root})
	}
	return scopes, nil
}

// ResolveConcept is Python resolve_concept: `<bundle>/<concept-id>` (with or without `.md`) to an
// absolute file. A reference that names a directory resolves to that directory's index.md; the
// concept file wins over the directory reading. Otherwise not_found.
func ResolveConcept(root, path string) (string, error) {
	ref := strings.TrimSuffix(path, ".md")
	ap := Join(root, ref+".md")
	if isFile(ap) {
		return ap, nil
	}
	asDir := Join(root, ref)
	if isDir(asDir) {
		names, err := RealFS.ListDir(asDir)
		if err == nil {
			if idx, ok := FindReservedName(names, "index.md"); ok {
				return filepath.Join(asDir, idx), nil
			}
		}
		return "", okferr.Newf(okferr.NotFound, "not found: %s is a directory without an index.md", path)
	}
	return "", okferr.Newf(okferr.NotFound, "not found: %s", path)
}
