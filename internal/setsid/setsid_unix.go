//go:build !windows

// Package setsid starts a program in its own session, so that closing the
// terminal it was started from does not take it down. An agent uses it for
// anything that has to outlive the shell call that started it (acmesh-vgr).
package setsid

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/gurucoyote/akmesh/internal/shared"
)

// Run starts PROG in a new session and waits, like the util-linux setsid.
//
//	setsid [-c] [-w] PROG [ARGS...]
//
// -w waits for the program and returns its exit code (default when not
// detached); -c makes the terminal on stdin the session's own.
func Run(cmd string, args []string, stdin *os.File, stdout, stderr *os.File) int {
	wait, ctty := true, false
	var rest []string
	for i, a := range args {
		switch a {
		case "-w", "--wait":
			wait = true
			continue
		case "-c", "--ctty":
			ctty = true
			continue
		case "-f", "--fork":
			wait = false
			continue
		case "--":
			rest = append(rest, args[i+1:]...)
		default:
			rest = append(rest, args[i:]...)
		}
		break
	}
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "setsid: usage: setsid [-w] [-f] PROGRAM [ARGS...]")
		return 127
	}
	child := exec.Command(rest[0], rest[1:]...)
	child.Stdin, child.Stdout, child.Stderr = stdin, stdout, stderr
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: ctty}
	if err := child.Start(); err != nil {
		fmt.Fprintf(stderr, "setsid: %v\n", err)
		return shared.ChildStatus(err)
	}
	if !wait {
		return 0
	}
	return shared.ChildStatus(child.Wait())
}
