//go:build !linux

package tools

// ss reads /proc/net, which Windows does not have; for the Windows build the
// command is absent (akmesh answers "command is not present"), which is the
// same rule netstat and ip follow in scripts/cmds.txt.

import (
	"fmt"
	"os"
)

func runSS(args []string, stdin, stdout, stderr *os.File) int {
	fmt.Fprintln(stderr, "ss: this build has no socket tables to read (Linux only)")
	return 1
}
