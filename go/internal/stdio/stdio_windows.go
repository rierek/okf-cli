//go:build windows

package stdio

import "os"

// duplicate returns the file itself: Windows has no SIGPIPE, so no duplicate is needed.
func duplicate(_ int, original *os.File, _ string) *os.File { return original }
