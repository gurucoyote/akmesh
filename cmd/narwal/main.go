// Command narwal is the container command from the narwal module, reachable as
// its own command inside the akmesh binary. The code is not in this repository:
// see github.com/gurucoyote/narwal, which akmesh requires and replaces with the
// local checkout.
//
// The policy call is here on purpose: the module knows nothing about akmesh'
// Landlock layer. Windows needs nothing in this file either - the module asks
// the embedder for a route (narwal.SetForward) and wire_windows.go supplies
// akmesh' one.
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
