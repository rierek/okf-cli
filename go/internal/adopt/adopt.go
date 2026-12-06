// Package adopt is `okf adopt`: project Markdown files moved into an OKF bundle in one run. It
// plans the moves and every link rewrite, and with --apply moves the files with git, gives each
// moved file without frontmatter one, rewrites the links in the spec 0.3 form, rewrites plain
// mentions of the old paths like rewrite-path, runs the checks of the bundle and lists the
// mentions that are left.
package adopt

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/check"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/diffs"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/okflink"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/rewrite"
	"github.com/rierek/okf-cli/go/internal/spec"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

// Register attaches the `adopt` command.
func Register(app *cli.App) {
	app.Attach("adopt", cli.Spec{
		Args: []cli.Arg{
			{Flags: []string{"--bundle"}, Required: true, Help: "bundle of the catalogue the files move into"},
			{Flags: []string{"--by"}, Required: true,
				Help: "actor for generated.by: your own agent/model id, or human:<id> if the user wrote the text"},
			{Flags: []string{"--move"}, Action: cli.Append, Nargs: cli.Exactly(3), Required: true,
				Metavar: []string{"OLD", "NEW", "TYPE"},
				Help:    "move OLD to NEW (paths relative to the git repository) and give it type TYPE; repeatable"},
			{Flags: []string{"--apply"}, Action: cli.StoreTrue, Help: "do it (default: print the plan and the link rewrites only)"},
			cli.JSON(),
		},
		Handler: run,
	})
}

// skipDirs are the directories no scan enters.
var skipDirs = map[string]bool{".git": true, ".fts": true, ".tagvec": true, "node_modules": true, ".venv": true, "__pycache__": true}

type move struct{ old, new, typ string } // repo-relative, slash separated

func run(root string, a *cli.Args) (any, error) {
	by, bundle, apply := a.String("by"), a.String("bundle"), a.Bool("apply")
	if _, _, ok := spec.ParseActorText(by); !ok {
		return nil, okferr.Newf(okferr.InvalidInput, "--by %s is not `<producer>/<version>` or `<scheme>:<id>` (no whitespace)",
			pytext.ReprStr(by))
	}
	if !filepath.IsLocal(bundle) {
		return nil, okferr.Newf(okferr.InvalidInput, "--bundle %s must be a bundle name inside the catalogue", bundle)
	}
	if !catalogue.RealFS.IsDir(catalogue.Join(root, bundle)) {
		return nil, okferr.Newf(okferr.NotFound, "not a directory: %s", bundle)
	}
	repo, err := repoRoot(root)
	if err != nil {
		return nil, err
	}
	var moves []move
	for _, m := range a.StringLists("move") {
		moves = append(moves, move{filepath.ToSlash(filepath.Clean(m[0])), filepath.ToSlash(filepath.Clean(m[1])), m[2]})
	}
	if err := guard(repo, root, bundle, moves); err != nil {
		return nil, err
	}
	realRoot, err := filepath.EvalSymlinks(root) // the paths of the repo are real paths
	if err != nil {
		return nil, err
	}
	layout, err := okflink.Open(realRoot)
	if err != nil {
		return nil, err
	}
	abs := map[string]string{}
	for _, m := range moves {
		abs[filepath.Join(repo, m.old)] = filepath.Join(repo, m.new)
	}
	// a published copy and an external bundle are not written: the bundle, every source and every
	// target must lie in a writable one
	for _, p := range append([]string{filepath.Join(realRoot, bundle)}, mapKeysAndValues(abs)...) {
		if err := layout.RefuseWrite(p); err != nil {
			return nil, err
		}
	}
	texts, edits, readOnly, err := planLinks(layout, repo, abs)
	if err != nil {
		return nil, err
	}

	out := pyjson.O("applied", apply)
	out.Set("moves", moveRows(moves))
	out.Set("links", linkRows(repo, edits))
	out.Set("read_only", okflink.ReadOnlyData(readOnly))
	if !a.JSON {
		printPlan(moves, edits, readOnly, apply)
	}
	files, links := textout.Plural(len(moves), "file", "files"), textout.Plural(len(edits), "link", "links")
	if !apply {
		if !a.JSON {
			stdio.Printf("adopt: would move %s, rewrite %s\n", files, links)
			envelope.Next(a.Rerun("--apply"))
			return nil, nil
		}
		envelope.Next(a.Rerun("--apply"))
		return out, nil
	}
	log := &report{json: a.JSON}
	if err := applyMoves(repo, moves, abs, texts, by, log); err != nil {
		return nil, err
	}
	for _, m := range moves {
		touched, _, skipped, err := rewrite.RewritePath(layout, realRoot, m.old, m.new)
		if err != nil {
			return nil, err
		}
		log.line("rewrite-path %s %s: written %s", m.old, m.new, textout.Plural(touched, "file", "files"))
		for _, c := range skipped {
			log.line("mentions: %s", c.Text())
		}
	}
	findings, err := check.Scan(root, bundle, nil, nil)
	if err != nil {
		return nil, err
	}
	if !a.JSON {
		stdio.Printf("$ okf --root %s check %s\n", root, bundle)
		_, _ = check.ReportFindings(findings, false, false, false) // the findings are the report, not a failure of adopt
	}
	left, err := leftover(layout, repo, moves)
	if err != nil {
		return nil, err
	}
	if !a.JSON {
		if len(left) == 0 {
			stdio.Print("no leftover mentions of old paths\n")
		} else {
			stdio.Print("leftover mentions of old paths (fix by hand, e.g. a ../ form adopt could not resolve; in a read-only bundle at its source):\n")
			for _, l := range left {
				stdio.Printf("  %s\n", l)
			}
		}
		stdio.Printf("adopt: moved %s, rewrote %s\n", files, links)
		adviseMigrate(root, findings)
		return nil, nil
	}
	adviseMigrate(root, findings)
	out.Set("frontmatter", log.added)
	out.Set("check", pyjson.O("findings", len(findings)))
	out.Set("leftover", left)
	return out, nil
}

// repoRoot is the top level of the git repository that holds root.
func repoRoot(root string) (string, error) {
	o, err := exec.Command("git", "-C", root, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", okferr.Newf(okferr.InvalidInput, "%s is not inside a git repository (adopt moves files with git mv)", root)
	}
	top, err := filepath.EvalSymlinks(strings.TrimSpace(string(o)))
	return top, err
}

// guard refuses the whole run, before any change, at the first move that cannot be made. OLD must
// be a regular file of the repository, not a symbolic link and not reached through one that leaves
// the repository; NEW must be a local `.md` path whose directory lies inside the bundle.
func guard(repo, root, bundle string, moves []move) error {
	bundleDir, err := filepath.EvalSymlinks(filepath.Join(root, bundle))
	if err != nil {
		return err
	}
	seen, seenOld := map[string]bool{}, map[string]bool{}
	for _, m := range moves {
		name := m.old + " -> " + m.new
		switch {
		case seenOld[m.old]:
			return okferr.Newf(okferr.InvalidInput, "move %s: %s is moved twice", name, m.old)
		case m.typ == "":
			return okferr.Newf(okferr.InvalidInput, "move %s: the type is empty", name)
		case !filepath.IsLocal(m.old) || !filepath.IsLocal(m.new):
			return okferr.Newf(okferr.InvalidInput, "move %s: paths must stay inside the repository (no .. and no absolute path)", name)
		case !exists(filepath.Join(repo, m.old)):
			return okferr.Newf(okferr.InvalidInput, "move %s: %s does not exist", name, m.old)
		case !isRegularInside(repo, filepath.Join(repo, m.old)):
			return okferr.Newf(okferr.InvalidInput, "move %s: %s is not a regular file inside the repository (a symbolic link is refused)", name, m.old)
		case !strings.HasSuffix(m.new, ".md"):
			return okferr.Newf(okferr.InvalidInput, "move %s: %s must end in .md", name, m.new)
		case !dirInside(bundleDir, filepath.Join(repo, filepath.Dir(m.new))):
			return okferr.Newf(okferr.InvalidInput, "move %s: %s lies outside the bundle %s", name, m.new, bundle)
		case git(repo, "ls-files", "--error-unmatch", "--", m.old) != nil:
			return okferr.Newf(okferr.InvalidInput, "move %s: %s is not tracked by git", name, m.old)
		case exists(filepath.Join(repo, m.new)) || seen[m.new]:
			return okferr.Newf(okferr.InvalidInput, "move %s: %s exists already (pick another slug)", name, m.new)
		case !isFile(filepath.Join(repo, filepath.Dir(m.new), "index.md")):
			return okferr.Newf(okferr.InvalidInput, "move %s: %s/index.md is missing: create it first", name, filepath.ToSlash(filepath.Dir(m.new)))
		}
		seen[m.new], seenOld[m.old] = true, true
	}
	return nil
}

func isFile(p string) bool { i, err := os.Stat(p); return err == nil && i.Mode().IsRegular() }

// isRegularInside reports whether p is a regular file itself (not a link) and its real path lies
// inside dir, so no directory link on the way leaves it.
func isRegularInside(dir, p string) bool {
	if i, err := os.Lstat(p); err != nil || !i.Mode().IsRegular() {
		return false
	}
	real, err := filepath.EvalSymlinks(p)
	return err == nil && within(dir, real)
}

// dirInside reports whether the real path of the directory dir lies inside parent (a path that
// does not exist yet cannot be checked and counts as outside).
func dirInside(parent, dir string) bool {
	real, err := filepath.EvalSymlinks(dir)
	return err == nil && within(parent, real)
}

func within(parent, p string) bool {
	r, err := filepath.Rel(parent, p)
	return err == nil && filepath.IsLocal(r)
}
func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func git(repo string, args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// planLinks reads every Markdown file of the repo and returns, for each file whose links change,
// the new text (keyed by its absolute path now) and the edits. A file in a published or external
// bundle is left as it is and counted in readOnly.
func planLinks(layout *okflink.Layout, repo string, moves map[string]string) (texts map[string]string, edits []linkEdit, readOnly []okflink.ReadOnlyCount, err error) {
	texts = map[string]string{}
	err = walkFiles(repo, func(path string) error {
		if !strings.HasSuffix(path, ".md") {
			return nil
		}
		text, ok, err := catalogue.ReadFileVerbatim(path)
		if err != nil || !ok {
			return err
		}
		next, e := rewriteLinks(layout, text, path, moves)
		if r, ro := layout.ReadOnly(path); ro {
			if len(e) > 0 {
				readOnly = okflink.CountReadOnly(readOnly, r)
			}
			return nil
		}
		if len(e) > 0 {
			texts[path] = next
			for i := range e {
				e[i].file = rel(repo, path)
			}
			edits = append(edits, e...)
		}
		return nil
	})
	return texts, edits, readOnly, err
}

func rel(repo, path string) string {
	r, err := filepath.Rel(repo, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(r)
}

// walkFiles calls visit for every file below dir in name order, skipping skipDirs.
func walkFiles(dir string, visit func(path string) error) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		switch {
		case e.IsDir():
			if skipDirs[e.Name()] {
				continue
			}
			if err := walkFiles(p, visit); err != nil {
				return err
			}
		case e.Type().IsRegular():
			if err := visit(p); err != nil {
				return err
			}
		}
	}
	return nil
}

type report struct {
	json  bool
	added []string
}

func (r *report) line(format string, args ...any) {
	if !r.json {
		stdio.Printf(format+"\n", args...)
	}
}

// applyMoves moves the files with git, then writes the rewritten texts and the frontmatter.
func applyMoves(repo string, moves []move, abs map[string]string, texts map[string]string, by string, log *report) error {
	for _, m := range moves {
		if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(m.new)), 0o755); err != nil {
			return err
		}
		if err := git(repo, "mv", "--", m.old, m.new); err != nil {
			return okferr.Newf(okferr.Internal, "git mv %s %s: %v", m.old, m.new, err)
		}
	}
	at := spec.Utcnow().Format("2006-01-02T15:04:05Z")
	typeOf := map[string]string{}
	for _, m := range moves {
		typeOf[filepath.Join(repo, m.new)] = m.typ
	}
	// every file whose text changes, and every moved file, at the place it has now
	written := map[string]bool{}
	for old, text := range texts {
		dest := old
		if to, ok := abs[old]; ok {
			dest = to
		}
		if err := writeFile(repo, dest, text, typeOf, by, at, log); err != nil {
			return err
		}
		written[dest] = true
	}
	for _, m := range moves {
		dest := filepath.Join(repo, m.new)
		if written[dest] {
			continue
		}
		text, ok, err := catalogue.ReadFileVerbatim(dest)
		if err != nil || !ok {
			return err
		}
		if err := writeFile(repo, dest, text, typeOf, by, at, log); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(repo, path, text string, typeOf map[string]string, by, at string, log *report) error {
	if typ, moved := typeOf[path]; moved {
		if out, title, ok := withFrontmatter(text, path, typ, by, at); ok {
			text = out
			log.added = append(log.added, rel(repo, path))
			log.line("frontmatter added: %s (title %s: review title and description)", rel(repo, path), pytext.ReprStr(title))
		}
	}
	return diffs.WriteFileVerbatim(path, text)
}

// leftover lists the files that still mention an old path. A file in a read-only bundle is not
// fixed there: the line names the source to change instead.
func leftover(layout *okflink.Layout, repo string, moves []move) ([]string, error) {
	var left []string
	err := walkFiles(repo, func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(data) {
			return nil
		}
		text := string(data)
		for _, m := range moves {
			if strings.Contains(text, m.old) {
				line := fmt.Sprintf("%s still mentions %s", rel(repo, path), m.old)
				if r, ro := layout.ReadOnly(path); ro {
					line += ": " + r.Hint()
				}
				left = append(left, line)
			}
		}
		return nil
	})
	return left, err
}

// adviseMigrate ends a run with the Next step `okf migrate` when the bundle still sits below spec 0.3.
func adviseMigrate(root string, findings []check.Finding) {
	if check.MigrateAdvised(root, "", findings) {
		envelope.Next("okf migrate")
	}
}

// printPlan lists the moves and link rewrites; a preview names them with `would`.
func printPlan(moves []move, edits []linkEdit, readOnly []okflink.ReadOnlyCount, apply bool) {
	prefix := ""
	if !apply {
		prefix = textout.Stdout()("would") + " "
	}
	var sb strings.Builder
	for _, m := range moves {
		fmt.Fprintf(&sb, "%s%s%s -> %s (%s)\n", prefix, textout.Pad("move", 9), m.old, m.new, m.typ)
	}
	for _, e := range edits {
		fmt.Fprintf(&sb, "%s%s%s: ](%s) -> ](%s)\n", prefix, textout.Pad("rewrite", 9), e.file, e.from, e.to)
	}
	for _, c := range readOnly {
		sb.WriteString("links: " + c.Text() + "\n")
	}
	stdio.Print(sb.String())
}

func mapKeysAndValues(m map[string]string) []string {
	var out []string
	for k, v := range m {
		out = append(out, k, v)
	}
	return out
}

func moveRows(moves []move) []pyjson.Obj {
	rows := make([]pyjson.Obj, len(moves))
	for i, m := range moves {
		rows[i] = pyjson.O("old", m.old, "new", m.new, "type", m.typ)
	}
	return rows
}

func linkRows(repo string, edits []linkEdit) []pyjson.Obj {
	rows := make([]pyjson.Obj, len(edits))
	for i, e := range edits {
		rows[i] = pyjson.O("file", e.file, "from", e.from, "to", e.to)
	}
	return rows
}
