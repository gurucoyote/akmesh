//go:build (linux && !amd64 && !arm64) || !linux

// Command tracedeps needs ptrace and a register layout we know, so it exists on
// linux/amd64 and linux/arm64 only. On any other target it says so instead of
// pretending (acmesh-n0p).
package tracedeps

import (
	"fmt"
	"os"
)

// Run reports that this target cannot trace.
func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	fmt.Fprintln(stderr, "tracedeps: tracing is built for linux/amd64 and linux/arm64 only")
	return 2
}
