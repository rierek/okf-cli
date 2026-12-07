//go:build windows

package install

// Windows has no execute bit and no umask. PATHEXT lookup is not built; okf install is untested there.

func isExecutable(string) bool { return true }

func umask() int { return 0 }
