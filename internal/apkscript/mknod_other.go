//go:build windows

package apkscript

import "os/exec"

// mknodNull is not available on Windows; the target tree simply keeps no device.
func mknodNull(path string) error {
	return nil
}

func setChroot(cmd *exec.Cmd, root string) {}
