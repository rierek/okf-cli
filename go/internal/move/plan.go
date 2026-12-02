package move

import (
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/linkscan"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
	"nas/volume1/data/git/okf-tools/go/internal/wikisync"
)

// The statuses of a WikilinkRecord. A `rewrite` is spliced into its file; the other two are only
// reported.
const (
	StatusRewrite          = "rewrite"
	StatusSkippedAmbiguous = "skipped-ambiguous"
	// StatusReadOnly marks an occurrence the move would rewrite in a read-only bundle: left as it is.
	StatusReadOnly          = "readonly"
	StatusCollisionAffected = "collision-affected"
)

// LinkRewrite is one markdown link target and the text that replaces it.
type LinkRewrite struct{ Old, New string }

// InboundRewrite is a link in the file Source (relative to the root) that points at the moved
// concept, and its replacement.
type InboundRewrite struct{ Source, Old, New string }

// SyncSource is a consumer concept (relative to the root) whose materialised canon blocks record
// the moved concept as their `source=`, and how many of them there are.
type SyncSource struct {
	Consumer string
	Blocks   int
}

// WikilinkRecord is one wikilink occurrence of the rename scan the move touches or reports: the
// wikisync record (Source, Region, Raw, Page; Start and End are offsets in the LF-normalised text
// the plan scanned, not in the stored file) with the plan's verdict. Status is one of the three
// Status constants and Candidates the paths the occurrence resolved to (after the move for a
// collision-affected one). NewRaw is the replacement token of a `rewrite` and empty otherwise.
// TurnsAmbiguous is set when the occurrence resolved to one concept before the move and does not
// afterwards.
type WikilinkRecord struct {
	wikisync.Wikilink
	NewRaw         string
	TurnsAmbiguous bool
}

// PathFieldRewrite is one path field of a concept's frontmatter the move rewrites: Source is the file
// before the move (catalogue-relative), Label the field as `check` names it (`superseded_by`,
// `sources[0].resource`), Path its key path for yamlpatch.SetPath.
type PathFieldRewrite struct {
	Source, Label, Old, New string
	Path                    []any
}

// ReadonlyInbound is one reference the move does not rewrite because its file is read-only: Kind is
// `link`, `wikilink`, `path-field` or `sync`, Old the reference as written, New what it would become.
type ReadonlyInbound struct{ Source, Kind, Old, New, Reason string }

// RenamePlan is the reference rewrites a move requires, computed without touching the disk (Python
// plan_rename).
type RenamePlan struct {
	// Inbound are the markdown links pointing at the moved file, the file itself excluded.
	Inbound []InboundRewrite
	// Outbound are the moved file's own links that resolve to another path from the new location
	// (and a link to itself), each rewritten so that it keeps its target.
	Outbound []LinkRewrite
	// PathFields are the path fields that name the moved file (inbound) or that the moved file itself
	// holds, each with its new value.
	PathFields []PathFieldRewrite
	// ReadonlyInbound are the links and wikilinks to the moved file that lie in a published or
	// external bundle: left unchanged, listed with the reason.
	ReadonlyInbound []ReadonlyInbound
	// Deprecate marks the moved file `status: deprecated` (archive): the edit joins the file's planned text.
	Deprecate bool
	// Wikilinks are the occurrences with status rewrite, skipped-ambiguous or collision-affected.
	Wikilinks []WikilinkRecord
	// WikilinkCollisions are the concepts that already carry the new basename.
	WikilinkCollisions []string
	// Bundles are the affected bundle names, sorted, and BundleRoots their roots: the reindex targets.
	Bundles     []string
	BundleRoots []string
	// SyncSources are the consumers whose canon blocks name the moved file as source.
	SyncSources []SyncSource
}

// splitLinkSuffix splits a link target into its path and its #anchor/?query tail, kept verbatim
// so a rewrite preserves deep links.
func splitLinkSuffix(raw string) (path, suffix string) {
	if i := strings.IndexAny(raw, "#?"); i != -1 {
		return raw[:i], raw[i:]
	}
	return raw, ""
}

// dedupe drops repeats and keeps the first occurrence of each, in order.
func dedupe[T comparable](xs []T) []T {
	seen := make(map[T]bool, len(xs))
	var out []T
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// listdir is os.listdir: the names in directory order, not sorted.
func listdir(dir string) ([]string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Readdirnames(-1)
}

// canonicalCasePath is abspath respelled the way the filesystem stores it.
//
// On a case-insensitive filesystem the caller may name a file in any casing, and every downstream
// comparison (the basename index, the markdown ref matrix, the self-reference check) then compares
// the caller's spelling against the scan's. Normalising once here keeps those comparisons exact
// rather than case-folded, which matters because a folded comparison would be wrong on a
// case-sensitive filesystem. The first entry in directory order that matches case-insensitively
// wins, as with os.listdir.
func canonicalCasePath(root, abspath string) string {
	rel := pyRelpath(abspath, root)
	if strings.HasPrefix(rel, "..") {
		return abspath
	}
	cur := root
	for _, seg := range strings.Split(rel, "/") {
		match := ""
		if names, err := listdir(cur); err == nil {
			low := pytext.Lower(seg)
			for _, e := range names {
				if pytext.Lower(e) == low {
					match = e
					break
				}
			}
		}
		if match == "" {
			match = seg
		}
		cur = catalogue.Join(cur, match)
	}
	return cur
}

// dropMd is name without its last three characters, the `.md` every caller has checked for.
func dropMd(name string) string {
	if len(name) < 3 {
		return ""
	}
	return name[:len(name)-3]
}

// lastSegment is the part of a wikilink page after its last `/`.
func lastSegment(page string) string { return page[strings.LastIndex(page, "/")+1:] }

// rewriteWikilinkRaw is `[[old|Label]]` -> `[[new|Label]]`, given the target's new
// catalogue-root-absolute path. Alias, heading/block suffix and an explicit `.md` carry over
// verbatim, so a deep link survives the rename.
//
// A path-qualified link keeps a path of the same depth, re-derived from the NEW location: carrying
// the old prefix over unchanged turned `[[a/old]]` into `[[a/new]]` after a move to bundle `b`, an
// address that resolves to nothing.
func rewriteWikilinkRaw(raw, newLink string) string {
	inner := raw[2 : len(raw)-2]
	cut := len(inner)
	if i := strings.IndexAny(inner, "#|"); i != -1 {
		cut = i
	}
	head, rest := inner[:cut], inner[cut:]
	md := ""
	if strings.HasSuffix(head, ".md") {
		md = ".md"
		head = head[:len(head)-3]
	}
	depth := len(strings.Split(head, "/"))
	segments := strings.Split(dropMd(strings.TrimLeft(newLink, "/")), "/")
	if depth > len(segments) {
		depth = len(segments)
	}
	return "[[" + strings.Join(segments[len(segments)-depth:], "/") + md + rest + "]]"
}

// samePath reports whether cands is exactly the one path link, case-insensitively.
func samePath(cands []string, link string) bool {
	return len(cands) == 1 && pytext.Lower(cands[0]) == pytext.Lower(link)
}

// containsPath reports whether cands holds the path link, case-insensitively.
func containsPath(cands []string, link string) bool {
	low := pytext.Lower(link)
	return slices.ContainsFunc(cands, func(c string) bool { return pytext.Lower(c) == low })
}

// indexAfterMove is the basename index as it will look once the move has happened.
//
// collisions are folded in because they come from the rename scan's wider reach: a same-named
// draft in staging is invisible to the index but visible to Obsidian, so leaving it out made the
// simulation call an address unique that the app will show as ambiguous.
//
// index already carries the archive precedence (it came out of BuildBasenameIndex), so every key
// untouched by the move stays correct by construction. The slot the move LANDS in is the one
// exception: it gains a brand-new candidate (newLink, plus any collisions) that was never subject
// to that precedence pass, so it is re-applied here. Archiving a concept whose basename an active
// concept still holds must not leave the freshly archived path next to that survivor as a second
// candidate; the survivor alone must win, exactly as in a freshly rebuilt index.
//
// The landing slot's key is the plain lower-cased basename, not the NFC-normalised key the index
// uses: Python does the same, so a basename that is not in NFC lands in a slot no lookup reads.
func indexAfterMove(index wikisync.BasenameIndex, oldLink, newLink string, collisions []string) wikisync.BasenameIndex {
	out := make(wikisync.BasenameIndex, len(index)+1)
	oldLow := pytext.Lower(oldLink)
	for k, v := range index {
		var kept []string
		for _, c := range v {
			if pytext.Lower(c) != oldLow {
				kept = append(kept, c)
			}
		}
		if len(kept) > 0 {
			out[k] = kept
		}
	}
	key := pytext.Lower(dropMd(pyBasename(newLink)))
	slot := dedupe(slices.Concat(out[key], []string{newLink}, collisions))
	out[key] = wikisync.ApplyArchivePrecedence(slot)
	return out
}

// planWikilinkRewrites is the wikilink half of PlanRename: the occurrences that are rewritten,
// skipped as ambiguous or affected by a collision, and the concepts that ALREADY carry the new
// basename.
//
// Renaming into an occupied basename turns every rewritten `[[old]]`, and every pre-existing
// `[[new]]` elsewhere, from a unique address into an ambiguous one, which is the very corruption
// the skipped-ambiguous rule refuses to commit. The caller decides; this function only refuses to
// hide it.
//
// A plain `[[name]]` carries no path, so a move keeping the basename leaves it valid, but a
// path-qualified `[[dir/name]]` does not survive one, which is why there is no basename
// short-circuit: every candidate occurrence is compared against the token the move would produce,
// and only a difference is planned. An occurrence whose page part is ambiguous is reported, never
// rewritten: guessing which of several same-named concepts the author meant is a coin flip.
func planWikilinkRewrites(root, oldAbs, newAbs string) ([]WikilinkRecord, []string, error) {
	oldBase, newBase := dropMd(pyBasename(oldAbs)), dropMd(pyBasename(newAbs))
	index, err := wikisync.BuildBasenameIndex(root)
	if err != nil {
		return nil, nil, err
	}
	oldLink := "/" + pyRelpath(oldAbs, root)
	newLink := "/" + pyRelpath(newAbs, root)
	seq, err := linkscan.IterRenameScanMd(root)
	if err != nil {
		return nil, nil, err
	}
	files := slices.Collect(seq)
	// Collisions come from the rename scan's own reach, not from the resolution index: the index
	// skips staging, assets and root-level files, every one of which this rename rewrites and
	// Obsidian itself indexes.
	oldLow, newLow := pytext.Lower(oldLink), pytext.Lower(newLink)
	newKey := wikisync.NormalizeKey(newBase)
	var collisions []string
	for _, ap := range files {
		c := "/" + pyRelpath(ap, root)
		low := pytext.Lower(c)
		if wikisync.NormalizeKey(dropMd(pyBasename(c))) == newKey && low != oldLow && low != newLow {
			collisions = append(collisions, c)
		}
	}
	sort.Strings(collisions)
	// Casefolded, because Resolve is (D06). A case-sensitive filter here silently excluded every
	// case-variant inbound link from the plan, which the very rename that was supposed to carry
	// them would have orphaned.
	oldKey := wikisync.NormalizeKey(oldBase)
	after := indexAfterMove(index, oldLink, newLink, collisions)
	var out []WikilinkRecord
	for _, ap := range files {
		rel := pyRelpath(ap, root)
		text, err := catalogue.ReadFile(ap)
		if err != nil {
			return nil, nil, err
		}
		for _, w := range wikisync.ParseWikilinks(text, rel) {
			key := wikisync.NormalizeKey(lastSegment(w.Page))
			if key != oldKey && key != newKey {
				continue
			}
			// Resolve the occurrence against the catalogue as it is and as it will be. Deciding
			// from the token alone missed the case where the token does not change but its
			// meaning does: a basename-preserving move into a bundle where another concept shares
			// the name turned a unique address ambiguous with nothing to rewrite and nothing said.
			status, cands := wikisync.Resolve(index, rel, w.Page)
			wasOurs := status == "resolved" && samePath(cands, oldLink)
			newRaw := w.Raw
			if wasOurs {
				newRaw = rewriteWikilinkRaw(w.Raw, newLink)
			}
			pageAfter, _, _ := wikisync.SplitWikilinkInner(newRaw[2 : len(newRaw)-2])
			statusAfter, candsAfter := wikisync.Resolve(after, rel, pageAfter)
			turns := status == "resolved" && statusAfter != "resolved"
			rec := WikilinkRecord{Wikilink: w}
			switch {
			case wasOurs && newRaw != w.Raw:
				rec.Status, rec.Candidates, rec.NewRaw, rec.TurnsAmbiguous = StatusRewrite, cands, newRaw, turns
			case key == oldKey && status == "ambiguous" && containsPath(cands, oldLink):
				rec.Status, rec.Candidates = StatusSkippedAmbiguous, cands
			case turns:
				// Either a bystander already pointing at the basename this move is about to
				// occupy, or a link whose token does not change but whose target set does. Both
				// lose a unique address without a byte of them being touched.
				rec.Status, rec.Candidates, rec.TurnsAmbiguous = StatusCollisionAffected, candsAfter, true
			default:
				continue
			}
			out = append(out, rec)
		}
	}
	return out, collisions, nil
}

// PlanRename computes the reference rewrites a move oldAbs -> newAbs requires WITHOUT touching
// disk, so it also drives the dry-run preview. The paths are absolute.
//
// Every link is read and written through the locator. An inbound link keeps its form: a relative one
// becomes the relative path from its source to the new location, a rooted one stays rooted inside
// the bundle, one in the legacy `/<bundle>/…` form or one across bundles becomes relative. A link of
// the moved file itself is rewritten only when it resolves to another path from the new location
// (a link to the file itself follows it), keeping its form, a trailing slash and its suffix.
func PlanRename(root, oldAbs, newAbs string) (*RenamePlan, error) {
	oldAbs, newAbs = pyAbspath(oldAbs), pyAbspath(newAbs)
	plan := &RenamePlan{}
	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	refs, err := linkscan.BuildRefMatrix(layout, oldAbs)
	if err != nil {
		return nil, err
	}
	for _, r := range refs {
		srcAbs := pyAbspath(catalogue.Join(layout.Root(), r.Source))
		if srcAbs == oldAbs {
			continue // a self-reference is the outbound pass's
		}
		if r.Field != "" {
			if f, err := inboundPathField(layout, srcAbs, r, newAbs); err != nil {
				return nil, err
			} else if f != nil {
				plan.PathFields = append(plan.PathFields, *f)
			}
			continue
		}
		_, suffix := splitLinkSuffix(r.Raw)
		t := layout.Resolve(srcAbs, r.Raw, okflink.BodyLink)
		rooted := strings.HasPrefix(r.Raw, "/") && t.Fallback != okflink.LegacyCatalogue
		if newRaw := layout.Link(srcAbs, newAbs, rooted) + suffix; newRaw != r.Raw {
			plan.Inbound = append(plan.Inbound, InboundRewrite{r.Source, r.Raw, newRaw})
		}
	}
	src := oldAbs
	if !pyExists(oldAbs) {
		src = newAbs
	}
	srcText, err := catalogue.ReadFile(src)
	if err != nil {
		return nil, err
	}
	for _, m := range linkscan.MdLinks(frontmatter.Read(srcText).Body) {
		if newRaw, ok := ownLinkAfterMove(layout, oldAbs, newAbs, m.Target, okflink.BodyLink); ok && newRaw != m.Target {
			plan.Outbound = append(plan.Outbound, LinkRewrite{m.Target, newRaw})
		}
	}
	plan.Outbound = dedupe(plan.Outbound)
	if catalogue.IsConcept(pyBasename(newAbs), frontmatter.Read(srcText).Data()) {
		for _, f := range spec.PathFields(frontmatter.Read(srcText).Data(), false) {
			// a value that names no file (host path, hull-relative, prose) is none of ours (D78)
			if oldT := layout.Resolve(oldAbs, f.Value.Value, okflink.PathField); !oldT.Exists {
				continue
			}
			if newRaw, ok := ownLinkAfterMove(layout, oldAbs, newAbs, f.Value.Value, okflink.PathField); ok && newRaw != f.Value.Value {
				plan.PathFields = append(plan.PathFields, PathFieldRewrite{pyRelpath(oldAbs, root), f.Label, f.Value.Value, newRaw, yamlPath(f.KeyPath)})
			}
		}
	}
	var bundles, roots []string
	for _, p := range []string{oldAbs, newAbs} {
		if b, ok := layout.BundleOf(p); ok && !slices.Contains(bundles, b.Name) {
			bundles, roots = append(bundles, b.Name), append(roots, b.Root)
		}
	}
	plan.Bundles, plan.BundleRoots = bundles, roots
	sort.Strings(plan.Bundles)
	sort.Strings(plan.BundleRoots)
	plan.Wikilinks, plan.WikilinkCollisions, err = planWikilinkRewrites(root, oldAbs, newAbs)
	if err != nil {
		return nil, err
	}
	oldSource := "/" + pyRelpath(oldAbs, root)
	plan.SyncSources, err = findSyncSourceRefs(root, oldSource)
	if err != nil {
		return nil, err
	}
	plan.dropReadOnly(layout, oldSource, "/"+pyRelpath(newAbs, root))
	return plan, nil
}

// dropReadOnly moves every inbound link, rewritable wikilink and sync consumer (its `source=` oldSource
// would become newSource) whose file is read-only (published copy or external bundle) from the edits
// to ReadonlyInbound: such a file is never written.
func (p *RenamePlan) dropReadOnly(layout *okflink.Layout, oldSource, newSource string) {
	why := func(source string) (string, bool) {
		r, ro := layout.ReadOnly(catalogue.Join(layout.Root(), source))
		return r.Bundle + ": " + r.String(), ro
	}
	p.Inbound = slices.DeleteFunc(p.Inbound, func(in InboundRewrite) bool {
		reason, ro := why(in.Source)
		if ro {
			p.ReadonlyInbound = append(p.ReadonlyInbound, ReadonlyInbound{in.Source, "link", in.Old, in.New, reason})
		}
		return ro
	})
	p.PathFields = slices.DeleteFunc(p.PathFields, func(f PathFieldRewrite) bool {
		reason, ro := why(f.Source)
		if ro {
			p.ReadonlyInbound = append(p.ReadonlyInbound, ReadonlyInbound{f.Source, "path-field", f.Label + ": " + f.Old, f.New, reason})
		}
		return ro
	})
	p.SyncSources = slices.DeleteFunc(p.SyncSources, func(s SyncSource) bool {
		reason, ro := why(s.Consumer)
		if ro {
			p.ReadonlyInbound = append(p.ReadonlyInbound, ReadonlyInbound{s.Consumer, "sync", "source=" + oldSource, "source=" + newSource, reason})
		}
		return ro
	})
	for i := range p.Wikilinks {
		r := &p.Wikilinks[i]
		if reason, ro := why(r.Source); ro && r.Status == StatusRewrite {
			p.ReadonlyInbound = append(p.ReadonlyInbound, ReadonlyInbound{r.Source, "wikilink", r.Raw, r.NewRaw, reason})
			r.Status = StatusReadOnly
		}
	}
}

// yamlPath is a key path of spec.PathField as yamlpatch.SetPath takes it: the step after `sources` is a
// list index.
func yamlPath(keyPath []string) []any {
	path := make([]any, len(keyPath))
	for i, k := range keyPath {
		path[i] = k
		if i > 0 && keyPath[i-1] == "sources" {
			if n, err := strconv.Atoi(k); err == nil {
				path[i] = n
			}
		}
	}
	return path
}

// inboundPathField is the rewrite of the path field r of the file srcAbs that names the moved file:
// the new value in the form the old one had (rooted stays rooted inside the bundle, D68; a legacy
// catalogue-form value too; across bundles it is relative), or nil when the value stays.
func inboundPathField(layout *okflink.Layout, srcAbs string, r linkscan.Ref, newAbs string) (*PathFieldRewrite, error) {
	text, err := catalogue.ReadFile(srcAbs)
	if err != nil {
		return nil, err
	}
	_, suffix := splitLinkSuffix(r.Raw)
	newRaw := layout.Link(srcAbs, newAbs, strings.HasPrefix(r.Raw, "/")) + suffix
	if newRaw == r.Raw {
		return nil, nil
	}
	for _, f := range spec.PathFields(frontmatter.Read(text).Data(), false) {
		if f.Label == r.Field {
			return &PathFieldRewrite{r.Source, f.Label, r.Raw, newRaw, yamlPath(f.KeyPath)}, nil
		}
	}
	return nil, nil
}

// ownLinkAfterMove is the text of the link raw of the moved file after the move: raw itself when it
// resolves to the same path from the new location, else the link to the same target written for the
// new location in the form raw had. ok is false for a value that names no file (URL, fragment).
func ownLinkAfterMove(layout *okflink.Layout, oldAbs, newAbs, raw string, form okflink.Form) (string, bool) {
	oldT := layout.Resolve(oldAbs, raw, form)
	if oldT.Kind == okflink.URL || oldT.Kind == okflink.Empty {
		return "", false
	}
	target := oldT.Abs
	if target == oldAbs {
		target = newAbs // a link to the file itself follows the file
	}
	if newT := layout.Resolve(newAbs, raw, form); norm.NFC.String(newT.Abs) == norm.NFC.String(target) &&
		newT.Kind != okflink.URL && newT.Kind != okflink.Empty {
		return raw, true
	}
	path, suffix := splitLinkSuffix(raw)
	// a body link in the legacy catalogue form becomes relative; a path field of that form is rooted
	// in the bundle (D68)
	rooted := strings.HasPrefix(raw, "/") && (form == okflink.PathField || oldT.Fallback != okflink.LegacyCatalogue)
	newRaw := layout.Link(newAbs, target, rooted)
	if strings.HasSuffix(path, "/") && !strings.HasSuffix(newRaw, "/") {
		newRaw += "/" // a directory keeps its trailing slash
	}
	return newRaw + suffix, true
}

// findSyncSourceRefs lists every concept carrying at least one materialised canon block whose
// `source=` is exactly sourceValue, with the number of such blocks, sorted by concept.
//
// Without this a rename of a canonical concept breaks the whole ownership graph into
// `source-missing`: the markdown link rewriters never see a `source=` attribute, because it is
// not a link. Staging directories are not pruned: a consumer in `_inbox`, `_archive` and the like
// must also get its `source=` repointed.
func findSyncSourceRefs(root, sourceValue string) ([]SyncSource, error) {
	scopes, err := catalogue.ResolveScopes(root, "", true, false)
	if err != nil {
		return nil, err
	}
	var out []SyncSource
	for _, sc := range scopes {
		for ap := range catalogue.IterAllMd(sc.Path, false) {
			text, err := catalogue.ReadFile(ap)
			if err != nil {
				return nil, err
			}
			// The body is a suffix of the text, so a text without the marker has no body with it.
			if !strings.Contains(text, catalogue.SyncOpenLit) {
				continue
			}
			body := frontmatter.Read(text).Body
			if !strings.Contains(body, catalogue.SyncOpenLit) {
				continue
			}
			n := 0
			for _, b := range wikisync.ParseSyncBlocks(body) {
				if b.Source == sourceValue {
					n++
				}
			}
			if n > 0 {
				out = append(out, SyncSource{pyRelpath(ap, root), n})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Consumer < out[j].Consumer })
	return out, nil
}
