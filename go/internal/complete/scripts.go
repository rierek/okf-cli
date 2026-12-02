package complete

import (
	_ "embed"
	"fmt"
)

// The shell code that makes a shell call `okf` with the completion environment.
//
// The three files are maintained here as source. Each shell sets the completion environment
// (_ARGCOMPLETE, COMP_LINE, COMP_POINT) and runs okf; protocol.go answers it.
var (
	//go:embed okf.zsh
	zshScript string
	//go:embed okf.bash
	bashScript string
	//go:embed okf.fish
	fishScript string
)

// Script is the completion code of a shell, "zsh", "bash" or "fish", without any managed header.
func Script(shell string) (string, error) {
	switch shell {
	case "zsh":
		return zshScript, nil
	case "bash":
		return bashScript, nil
	case "fish":
		return fishScript, nil
	}
	return "", fmt.Errorf("complete: no completion script for shell %q", shell)
}
