// Command wsl-init is the importer that registers a WSL distribution and writes its wsl.conf, reachable as its own command inside the akmesh
// binary.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/wslcmd"
)

func main() {
	policy.Enter()
	os.Exit(wslcmd.Init(os.Args[1:], os.Stdout, os.Stderr))
}
