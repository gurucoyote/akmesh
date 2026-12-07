//go:build linux

package tools

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/mount"
	"github.com/gurucoyote/akmesh/internal/mountwin"
	"github.com/gurucoyote/akmesh/internal/sshd"
	"github.com/gurucoyote/narwal"
)

// mount is ours and not u-root's (acmesh-2p6w): WSL starts its distribution
// with "/bin/mount --internal-only -t drvfs", and drvfs has to be handed to
// WSL's own /init. Registered here so the Windows binary keeps the command list
// it had - mount is a Linux-only command, as it was before.
//
// narwal is registered here for the same reason: a box is Linux namespaces, and
// the Windows build does not carry it (the build adds the name to OURS_ALL only
// for GOOS=linux). The command list therefore differs by platform, which is what
// the honest answer needs.
func init() {
	Commands["mount"] = mount.Run
	Commands["mountwin"] = mountwin.Run
	Commands["sshd"] = sshd.Run
	Commands["narwal"] = runNarwal
}

// runNarwal is the glue between the table's signature and narwal.Run, which
// takes the command name because it is also reached through cmd/narwal.
func runNarwal(args []string, stdin, stdout, stderr *os.File) int {
	return narwal.Run("narwal", args, stdin, stdout, stderr)
}
