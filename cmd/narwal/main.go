// Command narwal runs OCI images as short-lived boxes: pull, run, ps, stop.
//
// It runs Linux namespaces. On Windows the call is handed to the WSL distribution
// that carries /bin/akmesh, because a box cannot run natively there.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/narwal"
	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/usage"
)

func main() {
	policy.Enter()
	os.Exit(usage.RunNamed("narwal", os.Args[1:], os.Stdin, os.Stdout, os.Stderr, narwal.Run))
}
