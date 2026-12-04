// The TUI state file: what the TUI remembers between sessions. It is not the user config
// (~/.config/okf/config.toml, which the user writes) and not part of any catalogue. Pattern from
// lif internal/tui/config/state.go at commit 2056715, adapted: JSON under $XDG_STATE_HOME.

package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/diffs"
)

// maxRememberedRoots caps the list of roots used before, most recent first.
const maxRememberedRoots = 20

// tuiState is the content of the state file.
type tuiState struct {
	Roots []string `json:"roots"` // roots used in earlier sessions, most recent first
}

// statePath is $XDG_STATE_HOME/okf/tui.json; an unset or relative XDG_STATE_HOME means
// ~/.local/state.
func statePath() string {
	base := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(catalogue.ExpandUser("~"), ".local", "state")
	}
	return filepath.Join(base, "okf", "tui.json")
}

// errCorruptState marks a state file that holds no valid JSON.
var errCorruptState = errors.New("corrupt state file")

// stateMu serializes the read-modify-write of rememberRoot: two switches in quick succession each
// run as a command of their own.
var stateMu sync.Mutex

// loadState reads the state file. A missing file is the empty state; an unreadable or corrupt one
// is an error that names the path.
func loadState() (tuiState, error) {
	path := statePath()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return tuiState{}, nil
	}
	if err != nil {
		return tuiState{}, err
	}
	var s tuiState
	if err := json.Unmarshal(data, &s); err != nil {
		return tuiState{}, fmt.Errorf("%w: %s: %w", errCorruptState, path, err)
	}
	return s, nil
}

// rememberRoot puts root at the front of the roots used before. The file is replaced atomically.
// A file that holds no valid JSON is the state of a crash or a hand edit and loses its content:
// remembering starts from the empty state, so a broken file never blocks it for good.
func rememberRoot(root string) error {
	stateMu.Lock()
	defer stateMu.Unlock()
	s, err := loadState()
	if err != nil && !errors.Is(err, errCorruptState) {
		return err
	}
	s.Roots = slices.DeleteFunc(s.Roots, func(r string) bool { return r == root })
	s.Roots = append([]string{root}, s.Roots...)
	if len(s.Roots) > maxRememberedRoots {
		s.Roots = s.Roots[:maxRememberedRoots]
	}
	path := statePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return diffs.WriteFileVerbatim(path, string(data))
}
