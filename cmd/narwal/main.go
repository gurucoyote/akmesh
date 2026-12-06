//go:build !windows

// Command narwal is the container command from the narwal module, reachable as
// its own command inside the akmesh binary. The code is not in this repository:
// see github.com/gurucoyote/narwal, which akmesh requires and replaces with the
// local checkout. The Windows variant of this main lives in main_windows.go and
// forwards into the akmesh WSL distribution instead.
//
// The policy call is here on purpose: the module knows nothing about akmesh's
// Landlock layer.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/usage"
	"github.com/gurucoyote/narwal"
)

func main() {
	policy.Enter()
	os.Exit(usage.RunNamed("narwal", os.Args[1:], os.Stdin, os.Stdout, os.Stderr, narwal.Run))
}
