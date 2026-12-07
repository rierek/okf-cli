//go:build unix

package stdio

import (
	"errors"
	"os"
	"syscall"
)

func duplicate(fd int, original *os.File, name string) *os.File {
	dup, err := syscall.Dup(fd)
	if err != nil {
		return original
	}
	syscall.CloseOnExec(dup)
	return os.NewFile(uintptr(dup), name)
}

// brokenPipe reports a write to a pipe whose reader is gone.
func brokenPipe(err error) bool { return errors.Is(err, syscall.EPIPE) }
