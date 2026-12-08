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
	args := os.Args[1:]
	// narwal decides from argv whether it runs embedded: it looks for the word
	// "narwal" as the second argument and re-executes the binary as
	// "narwal __init ..." when it finds it. The multicall dispatcher has already
	// shifted that word away (os.Args = os.Args[1:]), so the helper was started
	// as a bare "__init" and the dispatcher refused it as an unknown command
	// (acmesh-t4oe). Put the word back where narwal reads it; the arguments
	// handed to Run stay exactly as the dispatcher left them.
	os.Args = append([]string{os.Args[0], "narwal"}, args...)
	os.Exit(usage.RunNamed("narwal", args, os.Stdin, os.Stdout, os.Stderr, narwal.Run))
}
