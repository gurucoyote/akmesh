//go:build unix

package timeout

import (
	"os"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// forwarded are the signals that end timeout; the command gets them instead.
var forwarded = []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT}

// ownGroup puts the command into a process group, so that what it started ends
// with it, and returns how to address a process id then.
// shortcut: in the foreground of a terminal the command keeps our group, as it
// could not read the terminal otherwise, and only the command itself is ended.
func ownGroup(cmd *exec.Cmd) func(pid int) int {
	for fd := range 3 {
		if fg, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP); err == nil && fg == unix.Getpgrp() {
			return func(pid int) int { return pid }
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func(pid int) int { return -pid }
}

func signalName(sig os.Signal) string {
	return strings.TrimPrefix(unix.SignalName(sig.(syscall.Signal)), "SIG")
}
