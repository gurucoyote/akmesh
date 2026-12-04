// Command wsl-delete is the command that unregisters a WSL distribution, reachable as its own command inside the akmesh
// binary.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/wslcmd"
)

func main() {
	policy.Enter()
	os.Exit(wslcmd.Delete(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
