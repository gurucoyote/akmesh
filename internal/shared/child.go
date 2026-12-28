package shared

import (
	"errors"
	"io/fs"
	"os/exec"
	"syscall"
)

// ChildStatus is what a command like env or timeout exits with for the program
// it ran, given the error of [exec.Cmd]: the program's own status, 128+n when
// signal n ended it, 127 when it was not found and 126 when it cannot be run.
func ChildStatus(err error) int {
	if err == nil {
		return 0
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return exit.ExitCode()
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return 127
	}
	return 126
}
