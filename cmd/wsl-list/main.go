// Command wsl-list is the list of registered WSL distributions, reachable as its own command inside the akmesh
// binary.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/wslcmd"
)

func main() {
	policy.Enter()
	os.Exit(wslcmd.List(os.Args[1:], os.Stdout, os.Stderr))
}
