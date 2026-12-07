//go:build unix

package stdio

import (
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
