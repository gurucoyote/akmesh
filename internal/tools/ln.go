package tools

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/forked/ln"
)

// runLn is the glue between the command table and the forked u-root command.
// The fork keeps the upstream code and its copyright; see
// internal/forked/ln/ln.go for the list of local changes.
func runLn(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return ln.Run(args, stdin, stdout, stderr)
}
