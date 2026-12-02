// Command narwal runs OCI images as short-lived boxes: pull, run, ps, stop.
//
// It is Linux only. The Windows build leaves the command out, the same way mount
// and the namespace tools are left out there.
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
