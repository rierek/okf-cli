package tagwrite

import (
	"os"
	"path/filepath"
)

// insideCatalogue is whether root is the catalogue directory kc or lies below it. Every ancestor of
// root is compared with kc by file identity, so a spelling that differs in case on a case-insensitive
// file system, a firmlink or a symbolic link does not hide it.
func insideCatalogue(root, kc string) bool {
	kcInfo, err := os.Stat(kc)
	if err != nil {
		return false
	}
	dir, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for {
		if info, err := os.Stat(dir); err == nil && os.SameFile(info, kcInfo) {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}
