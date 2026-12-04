// Command wsl-default is the command that picks the default WSL distribution, reachable as its own command inside the akmesh
// binary.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/wslcmd"
)

func main() {
	policy.Enter()
	os.Exit(wslcmd.Default(os.Args[1:], os.Stdout, os.Stderr))
}
