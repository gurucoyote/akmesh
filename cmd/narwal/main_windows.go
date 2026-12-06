//go:build windows

// Command narwal on Windows: the call is handed to /bin/akmesh in the WSL
// distribution, because a box is Linux namespaces and Windows has none of them
// (acmesh-4uu2). That path names akmesh artefacts - the distribution, its
// /bin/akmesh, the wsl-init helper - so it lives here, not in the narwal
// module, which says honestly that it needs Linux.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/usage"
	"github.com/gurucoyote/akmesh/internal/wslrun"
)

func main() {
	policy.Enter()
	os.Exit(usage.RunNamed("narwal", os.Args[1:], os.Stdin, os.Stdout, os.Stderr,
		func(cmd string, args []string, stdin *os.File, stdout, stderr *os.File) int {
			return wslrun.Run(cmd, args, stdin, stdout, stderr)
		}))
}
