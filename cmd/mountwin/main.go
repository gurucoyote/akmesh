//go:build linux

// Command mountwin mounts the Windows drives WSL did not mount at start. Linux
// only, like mount: a Windows drive does not exist without WSL.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/mountwin"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/usage"
)

func main() {
	policy.Enter()
	os.Exit(usage.RunNamed("mountwin", os.Args[1:], os.Stdin, os.Stdout, os.Stderr,
		func(_ string, args []string, stdin, stdout, stderr *os.File) int {
			return mountwin.Run(args, stdin, stdout, stderr)
		}))
}
