//go:build linux

// Command sshd is the SSH server. Linux only: it runs processes under a user
// account, and a Windows build would have to invent its own pty story.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/sshd"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/usage"
)

func main() {
	policy.Enter()
	os.Exit(usage.RunNamed("sshd", os.Args[1:], os.Stdin, os.Stdout, os.Stderr,
		func(_ string, args []string, stdin, stdout, stderr *os.File) int {
			return sshd.Run(args, stdin, stdout, stderr)
		}))
}
