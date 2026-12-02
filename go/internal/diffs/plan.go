package diffs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
)

// renameOver is the rename that puts the synced temp file in place; a variable so tests can fail
// the write after the temp file exists.
var renameOver = os.Rename

// WriteFileVerbatim is Python write_file_verbatim: text written as UTF-8 with no newline
// translation. Python raises UnicodeEncodeError on a str that holds a lone surrogate, after it has
// truncated the file; text that is not valid UTF-8 is that str here, and is refused before the
// file is touched. An existing file is replaced atomically (temp file in the same directory,
// synced, then renamed over the target), so a crash or full disk never leaves it truncated; its
// permission bits are kept, and a symbolic link is followed so the link itself stays. The file
// gets a new inode: hard links split, owner and group become the writer's, and xattrs, ACLs and
// setuid bits are not kept. A missing file is created.
func WriteFileVerbatim(path, text string) error {
	if !utf8.ValidString(text) {
		return errors.New("write " + path + ": text is not valid UTF-8")
	}
	target, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		return createFile(path, text)
	}
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("write " + path + ": not a regular file")
	}
	// The rename below ignores the file's own permissions; refuse what a truncating open would.
	probe, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	probe.Close()
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.WriteString(text)
	if err == nil {
		err = tmp.Sync()
	}
	if err == nil {
		err = tmp.Chmod(info.Mode().Perm())
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = renameOver(name, target)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

// createFile writes a file that does not exist yet (or a dangling link's target); no content can
// be lost.
func createFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// WritePlan is Python write_plan: it writes the new text of every entry under root, byte for byte,
// creating missing directories. Entries whose texts are equal are left alone, and so are entries
// that delete a file (nil New): the caller removes or moves that file. The first failure stops
// the run; the entries before it stay written.
func WritePlan(root string, plan []PlanEntry) error {
	for _, e := range plan {
		if e.New == nil || sameText(e.Old, e.New) {
			continue
		}
		ap := catalogue.Join(root, e.Path)
		if err := os.MkdirAll(dirname(ap), 0o777); err != nil {
			return err
		}
		if err := WriteFileVerbatim(ap, *e.New); err != nil {
			return err
		}
	}
	return nil
}

// dirname is Python os.path.dirname: everything before the last "/", without the trailing
// slashes unless the head is all slashes. Unlike filepath.Dir it does not clean the path, so a
// `..` behind a symbolic link still resolves in the file system, as it did for Python.
func dirname(p string) string {
	head := p[:strings.LastIndexByte(p, '/')+1]
	if strings.Trim(head, "/") != "" {
		head = strings.TrimRight(head, "/")
	}
	return head
}
