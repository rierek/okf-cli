//go:build windows

package stdio

import (
	"errors"
	"os"
	"syscall"
)

// duplicate returns the file itself: Windows has no SIGPIPE, so no duplicate is needed.
func duplicate(_ int, original *os.File, _ string) *os.File { return original }

// brokenPipe reports a write to a pipe whose reader is gone: Windows returns ERROR_NO_DATA (232) or
// ERROR_BROKEN_PIPE (109), not EPIPE.
func brokenPipe(err error) bool {
	return errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ERROR_BROKEN_PIPE) || errors.Is(err, syscall.Errno(232))
}
