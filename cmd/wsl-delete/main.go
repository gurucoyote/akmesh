// Command wsl-delete is part of the WSL management, reachable as its own command
// inside the akmesh binary.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/usage"
	"github.com/gurucoyote/akmesh/internal/wslcmd"
)

func main() {
	policy.Enter()
	os.Exit(usage.Run("wsl-delete", os.Args[1:], os.Stdin, os.Stdout, os.Stderr,
		func(args []string, stdin, stdout, stderr *os.File) int {
			return wslcmd.Delete(args, os.Stdin, os.Stdout, os.Stderr)
		}))
}
