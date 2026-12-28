//go:build !windows

package apkscript

import (
	"os/exec"
	"syscall"
)

// mknodNull creates a character device 1:3, the classical /dev/null.
func mknodNull(path string) error {
	return syscall.Mknod(path, syscall.S_IFCHR|0o666, int((1<<8)|3))
}

// setChroot makes cmd start inside root, with cmd.Dir counted from there.
func setChroot(cmd *exec.Cmd, root string) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Chroot: root}
}
