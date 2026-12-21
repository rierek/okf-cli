// Package okflink is the one locator of an OKF tree: which directories are bundles, which version
// each declares and which bundle a path lies in (D80). Callers resolve links against a Layout instead
// of assuming that the root they were given is a catalogue.
package okflink

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/spec"
)

// LayoutKind says how Open read its root.
type LayoutKind int

const (
	// Catalogue is a root with a catalogue marker: its child directories are the bundles.
	Catalogue LayoutKind = iota
	// SingleBundle is a root without marker whose index.md has frontmatter: the root is the bundle.
	SingleBundle
	// AssumedBundle is a root without marker and without root frontmatter: the root is taken as one
	// bundle, and the caller may print a note.
	AssumedBundle
)

// Bundle is one bundle of a layout. Name is the directory name, `_archive/<name>` for an archived
// bundle. Version is the declared okf_version, valid when Declared. Legacy is set for a bundle that
// declares 0.2 or earlier (major.minor only), declares nothing, or declares a value that is not dotted
// numbers.
type Bundle struct {
	Name, Root, Version string
	Declared, Legacy    bool
	External            bool
}

// Layout is the bundle set of one root, read once. BundleOf makes no file-system call.
type Layout struct {
	root    string
	kind    LayoutKind
	bundles []Bundle       // sorted by name
	byRoot  map[string]int // bundle root to index in bundles
	// realRoots is the bundle roots with their symbolic links resolved, parallel to bundles.
	realRoots []string

	published map[string]string // bundle name to the source path it is published from

	// A mount view: the bundle called mountName lies at mountDir but resolves as if it lay at
	// mountVirtual, `<catalogue>/<name>`. All three are empty for a layout without mount.
	mountDir, mountVirtual string
}

// Open reads root per D80: a catalogue marker makes it a catalogue (the child directories that
// catalogue.IsBundleDir accepts, plus every `_archive/<name>`, with `.okf.toml` `external` marking
// bundles); else root index.md frontmatter makes it one bundle; else it is assumed to be one bundle.
func Open(root string) (*Layout, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if !catalogue.RealFS.IsDir(root) {
		return nil, okferr.Newf(okferr.NotFound, "not a directory: %s", root)
	}
	if !catalogue.HasMarker(root) {
		kind := AssumedBundle
		if HasRootFrontmatter(root) {
			kind = SingleBundle
		}
		return newLayout(root, kind, []Bundle{newBundle(filepath.Base(root), root, false)}), nil
	}
	config, err := catalogue.LoadConfig(root)
	if err != nil {
		return nil, err
	}
	external := catalogue.ConfigStrings(config, "external")
	var bundles []Bundle
	add := func(prefix, dir string) error {
		dirs, err := catalogue.ChildBundles(dir)
		if err != nil {
			return err
		}
		for _, d := range dirs {
			bundles = append(bundles, newBundle(prefix+d.Name, d.Root, slices.Contains(external, prefix+d.Name)))
		}
		return nil
	}
	if err := add("", root); err != nil {
		return nil, err
	}
	if archive := filepath.Join(root, "_archive"); catalogue.RealFS.IsDir(archive) {
		if err := add("_archive/", archive); err != nil {
			return nil, err
		}
	}
	l := newLayout(root, Catalogue, bundles)
	l.published = publishedOf(config)
	return l, nil
}

// OpenMounted is Open(catalogueRoot) with the root of the bundle called name replaced by bundleDir:
// the view of a catalogue in which one bundle is checked or migrated from another place. A name the
// catalogue lacks is added as a new bundle. The `[published]` entry of that bundle is dropped: the
// directory stands for its source, and the copies of the other bundles stay read-only.
func OpenMounted(bundleDir, catalogueRoot, name string) (*Layout, error) {
	l, err := Open(catalogueRoot)
	if err != nil {
		return nil, err
	}
	bundleDir, err = filepath.Abs(bundleDir)
	if err != nil {
		return nil, err
	}
	if !catalogue.RealFS.IsDir(bundleDir) {
		return nil, okferr.Newf(okferr.NotFound, "not a directory: %s", bundleDir)
	}
	bundles := slices.Clone(l.bundles)
	mounted := newBundle(name, bundleDir, false)
	if i := slices.IndexFunc(bundles, func(b Bundle) bool { return b.Name == name }); i >= 0 {
		mounted.External = bundles[i].External
		bundles[i] = mounted
	} else {
		bundles = append(bundles, mounted)
	}
	mountedLayout := newLayout(l.root, l.kind, bundles)
	// The mount is the source its published copy is made from: it is authored here, so it is not read-only.
	mountedLayout.published = maps.Clone(l.published)
	delete(mountedLayout.published, name)
	mountedLayout.mountDir, mountedLayout.mountVirtual = bundleDir, filepath.Join(l.root, filepath.FromSlash(name))
	return mountedLayout, nil
}

func newLayout(root string, kind LayoutKind, bundles []Bundle) *Layout {
	slices.SortFunc(bundles, func(a, b Bundle) int { return strings.Compare(a.Name, b.Name) })
	byRoot := make(map[string]int, len(bundles))
	for i, b := range bundles {
		byRoot[b.Root] = i
	}
	realRoots := make([]string, len(bundles))
	for i, b := range bundles {
		realRoots[i] = realPath(b.Root)
	}
	return &Layout{root: root, kind: kind, bundles: bundles, byRoot: byRoot, realRoots: realRoots}
}

// ReadOnly is the write guard of a path: the reason a writer must not change abs, or ok false when
// it may. A file of an external bundle (`.okf.toml` `external`) and a file of a bundle that
// `.okf.toml` `[published]` maps to a source path are read-only. The path is made absolute and also
// read through its symbolic links, so a link inside a writable bundle that points into a read-only
// one is read-only too. A root that is a single bundle is never read-only, and neither is a
// catalogue without `[published]` entries for its own bundles.
func (l *Layout) ReadOnly(abs string) (r ReadOnlyReason, ok bool) {
	if l.kind != Catalogue {
		return ReadOnlyReason{}, false
	}
	abs, err := filepath.Abs(abs)
	if err != nil {
		return ReadOnlyReason{}, false
	}
	if b, found := l.BundleOf(abs); found {
		if r, ok := l.readOnlyBundle(b); ok {
			return r, true
		}
	}
	// No real != abs shortcut: a path given inside the target of a symlinked bundle is already real.
	real := realPath(abs)
	for i, b := range l.bundles {
		if within(l.realRoots[i], real) {
			if r, ok := l.readOnlyBundle(b); ok {
				return r, true
			}
		}
	}
	return ReadOnlyReason{}, false
}

// RelIn is abs relative to the root of the bundle that r names, slash separated and `.` for the
// root itself, read through symbolic links like ReadOnly does; "" when abs lies in no such place.
func (l *Layout) RelIn(r ReadOnlyReason, abs string) string {
	abs, err := filepath.Abs(abs)
	if err != nil {
		return ""
	}
	for i, b := range l.bundles {
		if b.Name != r.Bundle {
			continue
		}
		if rel, ok := relWithin(l.realRoots[i], realPath(abs)); ok {
			return rel
		}
		if rel, ok := relWithin(b.Root, abs); ok {
			return rel
		}
	}
	return ""
}

// relWithin is the slash-separated path of p below dir (`.` for dir itself).
func relWithin(dir, p string) (string, bool) {
	if !within(dir, p) {
		return "", false
	}
	rel, err := filepath.Rel(dir, p)
	return filepath.ToSlash(rel), err == nil
}

func (l *Layout) readOnlyBundle(b Bundle) (ReadOnlyReason, bool) {
	if b.External {
		return ReadOnlyReason{Bundle: b.Name}, true
	}
	if source := l.published[b.Name]; source != "" {
		return ReadOnlyReason{Bundle: b.Name, Source: source}, true
	}
	return ReadOnlyReason{}, false
}

// realPath is p with its symbolic links resolved; the part of p that does not exist yet is kept as
// written behind the longest existing prefix.
func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	dir := filepath.Dir(p)
	if dir == p {
		return p
	}
	return filepath.Join(realPath(dir), filepath.Base(p))
}

// ReadOnlyReason says why a bundle is read-only: Source is the path a published bundle is copied
// from, empty for an external bundle.
type ReadOnlyReason struct{ Bundle, Source string }

// String is the reason as one phrase.
func (r ReadOnlyReason) String() string {
	if r.Source == "" {
		return "external bundle"
	}
	return "published copy of " + r.Source
}

// Hint says where a change to a file of this bundle belongs.
func (r ReadOnlyReason) Hint() string {
	if r.Source == "" {
		return "external bundle, not changed here"
	}
	return "published copy, change it at the source " + r.Source
}

// publishedOf is the `[published]` table of a config: bundle name to source path. Entries whose
// value is no string are ignored.
func publishedOf(config map[string]any) map[string]string {
	table, _ := config["published"].(map[string]any)
	out := map[string]string{}
	for name, v := range table {
		if source, ok := v.(string); ok && source != "" {
			out[name] = source
		}
	}
	return out
}

// BundleRootOf is the root of the bundle that holds dir, decided like Open does but without listing
// anything: a root without catalogue marker is the bundle itself; below a catalogue root it is the
// first path segment (`_archive/<name>` for the archive). A dir that is root or lies outside it is its
// own root.
func BundleRootOf(root, dir string) string {
	if !catalogue.HasMarker(root) {
		return root
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return dir
	}
	segs := strings.Split(rel, string(filepath.Separator))
	n := 1
	if segs[0] == "_archive" {
		n = 2
	}
	return filepath.Join(append([]string{root}, segs[:min(n, len(segs))]...)...)
}

// Root is the directory Open was given.
func (l *Layout) Root() string { return l.root }

// Kind says how the root was read.
func (l *Layout) Kind() LayoutKind { return l.kind }

// IsCatalogue reports a root that holds bundles. A root is one bundle all the same when its
// `index.md` carries bundle frontmatter and its `.okf.toml` declares a glossary `[register]` and
// nothing of a catalogue: no other table or key, no `[register] copies` (published copies are a
// catalogue's), and no SPEC.md or TYPES.md at the root. A hull bundle keeps its register in that
// file; the file alone does not make it a catalogue. `--mount` takes a single bundle as its source
// and refuses a catalogue.
func (l *Layout) IsCatalogue() bool {
	if l.kind != Catalogue {
		return false
	}
	for _, name := range []string{"SPEC.md", "TYPES.md"} {
		if _, err := os.Stat(filepath.Join(l.root, name)); err == nil {
			return true
		}
	}
	config, err := catalogue.LoadConfig(l.root)
	if err != nil || !HasRootFrontmatter(l.root) {
		return true
	}
	register, ok := config["register"].(map[string]any)
	if !ok || len(config) != 1 {
		return true
	}
	_, copies := register["copies"]
	return copies
}

// Bundles is the bundle set sorted by name.
func (l *Layout) Bundles() []Bundle { return slices.Clone(l.bundles) }

// BundleOf is the bundle whose root holds the absolute path abs (the root itself included), by a
// lexical walk up the path; ok is false for a path outside every bundle root.
func (l *Layout) BundleOf(abs string) (Bundle, bool) {
	for p := filepath.Clean(abs); ; {
		if i, ok := l.byRoot[p]; ok {
			return l.bundles[i], true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return Bundle{}, false
		}
		p = parent
	}
}

func newBundle(name, root string, external bool) Bundle {
	version, declared := spec.DeclaredOkfVersion(root)
	return Bundle{Name: name, Root: root, Version: version, Declared: declared,
		Legacy: !declared || isLegacy(version), External: external}
}

// MajorMinor is the major and minor number of a dotted version; a missing minor is 0. ok is false for
// a value that is not dotted non-negative numbers.
func MajorMinor(version string) (major, minor int, ok bool) {
	var nums []int
	for _, part := range strings.Split(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || part[0] == '+' {
			return 0, 0, false
		}
		nums = append(nums, n)
	}
	for len(nums) < 2 {
		nums = append(nums, 0)
	}
	return nums[0], nums[1], true
}

// isLegacy reports a version whose major.minor is 0.2 or earlier, or that is not dotted numbers.
// Further parts are ignored: 0.2.1 is legacy, 0.3.1 is not.
func isLegacy(version string) bool {
	major, minor, ok := MajorMinor(version)
	return !ok || major == 0 && minor <= 2
}

// HasRootFrontmatter reports a root index.md that opens a frontmatter block.
func HasRootFrontmatter(root string) bool {
	doc, ok := catalogue.RootIndex(root)
	return ok && doc.Head != ""
}
