package tagwrite

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// The git guard of migrate: `--apply` writes only files that git can restore. A planned file that is
// modified, staged or untracked, or that lies outside a git work tree, blocks the write; a
// git-ignored file is not planned at all. Only the files of the plan count: other dirty files of the
// repository do not block.

// Kinds of the findings of step "git".
const (
	gitIgnored   = "ignored"
	gitDirty     = "dirty"
	gitUntracked = "untracked"
	gitNoRepo    = "no-repository"
)

// repoFile is one file seen from its repository: rel is the path below the toplevel, path the
// catalogue-relative path that reports name.
type repoFile struct{ rel, path string }

// gitGroups sorts the absolute files into the repositories they lie in, by toplevel. Files that lie
// in no work tree (or when git cannot answer) come back as outside. git is asked once per repository
// root, not once per directory: a directory without a `.git` of its own lies where its parent lies.
func gitGroups(root string, aps []string) (repos map[string][]repoFile, outside []string) {
	type where struct {
		top, prefix string
		ok          bool
	}
	dirs := map[string]where{}
	var locate func(dir string) where
	locate = func(dir string) where {
		if w, seen := dirs[dir]; seen {
			return w
		}
		var w where
		parent := filepath.Dir(dir)
		// a nested repository (.git) or a symlink starts a new lookup: git does not follow the link to the parent's repository
		if info, err := os.Lstat(dir); err != nil || info.Mode()&os.ModeSymlink != 0 || dir == root || !strings.HasPrefix(dir, root+string(filepath.Separator)) || hasGit(dir) {
			w.top, w.prefix, w.ok = gitLocate(dir)
		} else if pw := locate(parent); pw.ok {
			w = where{pw.top, pw.prefix + filepath.Base(dir) + "/", true}
		}
		dirs[dir] = w
		return w
	}
	repos = map[string][]repoFile{}
	for _, ap := range aps {
		w := locate(filepath.Dir(ap))
		if !w.ok {
			outside = append(outside, relPath(root, ap))
			continue
		}
		repos[w.top] = append(repos[w.top], repoFile{w.prefix + filepath.Base(ap), relPath(root, ap)})
	}
	return repos, outside
}

func hasGit(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

// gitLocate is the toplevel of the work tree that holds dir and the path of dir below it (with a
// trailing slash, empty at the toplevel).
func gitLocate(dir string) (top, prefix string, ok bool) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel", "--show-prefix").Output()
	if err != nil {
		return "", "", false
	}
	lines := strings.SplitN(strings.TrimRight(string(out), "\n"), "\n", 2)
	if lines[0] == "" {
		return "", "", false
	}
	if len(lines) == 2 {
		prefix = lines[1]
	}
	return lines[0], prefix, true
}

// gitRun runs git in the repository top with the NUL-separated names on stdin (none when nil) and returns the
// NUL-separated fields of stdout. An exit status of 1 is no failure (check-ignore without a match).
func gitRun(top string, names []string, args ...string) ([]string, error) {
	cmd := exec.Command("git", append([]string{"-C", top}, args...)...)
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	if names != nil {
		cmd.Stdin = strings.NewReader(strings.Join(names, "\x00") + "\x00")
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
			return nil, fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(errb.String()))
		}
	}
	fields := strings.Split(out.String(), "\x00")
	return fields[:len(fields)-1], nil // the last field is the empty rest after the final NUL
}

// ignoredFiles are the files of aps that git ignores, as catalogue-relative paths: one
// `git check-ignore` call per repository.
func ignoredFiles(root string, aps []string) (map[string]bool, error) {
	repos, _ := gitGroups(root, aps)
	ignored := map[string]bool{}
	for top, files := range repos {
		hits, err := gitRun(top, repoRels(files), "check-ignore", "-z", "--stdin")
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if slices.Contains(hits, f.rel) {
				ignored[f.path] = true
			}
		}
	}
	return ignored, nil
}

// unrestorable are the findings of the files of the plan that git could not restore after a write:
// modified or staged, untracked, or in no work tree. The order is that of paths.
func unrestorable(root string, paths []string) ([]migrateFinding, error) {
	aps := make([]string, len(paths))
	for i, p := range paths {
		aps[i] = filepath.Join(root, filepath.FromSlash(p))
	}
	repos, outside := gitGroups(root, aps)
	found := map[string]migrateFinding{}
	for _, p := range outside {
		found[p] = migrateFinding{p, "git", gitNoRepo, "not inside a git work tree: migrate needs a git repository for rollback"}
	}
	for top, files := range repos {
		// One status call per repository, narrowed to the directories of the plan: git status takes
		// no pathspec file, and a file list could exceed the length of a command line.
		args := []string{"status", "--porcelain=v1", "-z", "--untracked-files=all", "--"}
		dirs := map[string]bool{}
		for _, f := range files {
			dirs[pathpkg.Dir(f.rel)] = true
		}
		if !dirs["."] {
			for _, d := range slices.Sorted(maps.Keys(dirs)) {
				args = append(args, ":(literal)"+d)
			}
		}
		fields, err := gitRun(top, nil, args...)
		if err != nil {
			return nil, err
		}
		for i := 0; i < len(fields); i++ {
			if len(fields[i]) < 4 {
				continue
			}
			code, rel := fields[i][:2], fields[i][3:]
			if code[0] == 'R' || code[0] == 'C' {
				i++ // a rename or copy entry carries its source as the next field
			}
			for _, f := range files {
				if f.rel != rel {
					continue
				}
				if code == "??" {
					found[f.path] = migrateFinding{f.path, "git", gitUntracked, "untracked: git cannot restore it"}
				} else {
					found[f.path] = migrateFinding{f.path, "git", gitDirty, "has uncommitted changes (" + strings.TrimSpace(code) + "): commit or stash them first"}
				}
			}
		}
	}
	var out []migrateFinding
	for _, p := range paths {
		if f, ok := found[p]; ok {
			out = append(out, f)
		}
	}
	return out, nil
}

func repoRels(files []repoFile) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.rel
	}
	return out
}

// refuseApply is the refusal of `migrate --apply` for the blocking findings: every file by name,
// and for a file outside a work tree the root and the need of a repository.
func refuseApply(root string, blocking []migrateFinding) error {
	var b strings.Builder
	noRepo := false
	for _, f := range blocking {
		noRepo = noRepo || f.kind == gitNoRepo
		fmt.Fprintf(&b, "\n  %s (%s)", f.path, f.kind)
	}
	msg := fmt.Sprintf("migrate --apply refused: %d file(s) of the plan are not restorable with git; nothing was written:%s",
		len(blocking), b.String())
	if noRepo {
		msg += fmt.Sprintf("\n%s holds files outside a git work tree: migrate needs a git repository for rollback", root)
	} else {
		msg += "\nCommit or stash these files, then run migrate again."
	}
	return okferr.New(okferr.InvalidInput, msg)
}
