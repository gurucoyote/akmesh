// Command wslconf is the writer for /etc/wsl.conf inside a distribution, reachable as its own command inside the akmesh
// binary.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/wslcmd"
)

func main() {
	policy.Enter()
	os.Exit(wslcmd.Conf(os.Args[1:], os.Stdout, os.Stderr))
}
