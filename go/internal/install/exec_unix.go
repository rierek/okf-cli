//go:build unix

package install

import "syscall"

// isExecutable reports whether the file has an execute bit for the caller.
func isExecutable(fn string) bool { return syscall.Access(fn, 1) == nil }

// umask is the process umask.
func umask() int {
	m := syscall.Umask(0)
	syscall.Umask(m)
	return m
}
