package jobctl

import (
	"fmt"
	"os"
)

// Run has nothing to do on Windows: no tmux session runs an agent there.
func Run(argv []string) int {
	fmt.Fprintf(os.Stderr, "exe %s: not on Windows\n", Command)
	return 2
}
