//go:build !unix

package timeout

import (
	"os"
	"os/exec"
)

var forwarded []os.Signal

func ownGroup(*exec.Cmd) func(pid int) int { return func(pid int) int { return pid } }

func signalName(os.Signal) string { return "KILL" }
