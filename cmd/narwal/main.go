// Command narwal is the container command from the narwal module, reachable as
// its own command inside the akmesh binary. The code is not in this repository:
// see github.com/gurucoyote/narwal, which akmesh requires and replaces with the
// local checkout.
//
// The policy call is here on purpose: the module knows nothing about akmesh'
// Landlock layer. On Windows the module brings its own route: it answers the
// wsl- commands itself and hands every other command to /bin/narwal inside the
// distribution akmesh narwal wsl-init creates (distro_windows.go embeds the
// rootfs for it).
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
