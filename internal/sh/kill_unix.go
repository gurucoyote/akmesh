//go:build !windows

package sh

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
	"mvdan.cc/sh/v3/interp"
)

// killCall answers the half of kill that mvdan/sh leaves open. Since 3.15 the
// interpreter has its own kill builtin, but it only knows job specs (%1, %%,
// %+, %-) and cancels the goroutine behind them; a process id is refused with
// "no such job" (findJob, and TODO #171 in upstream). A harness kills processes
// by pid, and a user kills jobs by spec, so the handler takes the pids and hands
// the job specs to the builtin (acmesh-21i6).
func killCall(ctx context.Context, args []string) ([]string, error) {
	if len(args) == 0 || args[0] != "kill" {
		return args, nil
	}
	sigArgs, targets, list, ok := splitKillArgs(args[1:])
	if !ok || list || len(targets) == 0 {
		// -l/-L, a broken flag and a bare "kill" all belong to the
		// builtin: it lists signals and prints the usage.
		return args, nil
	}
	var pids, jobs []string
	for _, t := range targets {
		if strings.HasPrefix(t, "%") {
			jobs = append(jobs, t)
		} else {
			pids = append(pids, t)
		}
	}
	if len(pids) == 0 {
		return args, nil // only job specs: the builtin holds the job list
	}
	good := runKill(interp.HandlerCtx(ctx), pids, sigArgs)
	if len(jobs) > 0 {
		// Mixed call: the pids are done, the specs go to the builtin.
		// The exit status is then the builtin's, which is the limit of
		// a mixed call and is written down in the ticket.
		return append(append([]string{"kill"}, sigArgs...), jobs...), nil
	}
	if good {
		return []string{"true"}, nil
	}
	return []string{"false"}, nil
}

// splitKillArgs separates the signal flags from the targets, keeping the flags
// as they were typed so that the builtin can read them again.
func splitKillArgs(args []string) (sigArgs, targets []string, list, ok bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-l" || a == "-L":
			return sigArgs, targets, true, true
		case a == "-s" || a == "-n":
			if i+1 >= len(args) {
				return nil, nil, false, false
			}
			sigArgs = append(sigArgs, a, args[i+1])
			i++
		case len(sigArgs) > 0 && len(a) > 1 && a[0] == '-' && isNumber(a[1:]):
			targets = append(targets, a)
		case a == "--":
			targets = append(targets, args[i+1:]...)
			i = len(args)
		case len(a) > 1 && a[0] == '-' && (isNumber(a[1:]) || !isFlagLike(a[1:])):
			// -TERM, -9 and -0 are signals. After one, as in kill -9 -123, a
			// number is a process group.
			sigArgs = append(sigArgs, a)
		default:
			targets = append(targets, a)
		}
	}
	return sigArgs, targets, false, true
}

// runKill sends the signal to the pids. 0 is the caller's process group and a
// negative number is a process group, both passed through as ash does.
func runKill(hc interp.HandlerContext, pids, sigArgs []string) bool {
	stderr := hc.Stderr // where the command's own 2>/dev/null leads
	sig := syscall.SIGTERM
	switch len(sigArgs) {
	case 0:
	case 1:
		s, ok := parseSignal(sigArgs[0][1:])
		if !ok {
			fmt.Fprintf(stderr, "kill: %s: invalid signal\n", sigArgs[0][1:])
			return false
		}
		sig = s
	default:
		s, ok := parseSignal(sigArgs[1])
		if !ok {
			fmt.Fprintf(stderr, "kill: %s: invalid signal\n", sigArgs[1])
			return false
		}
		sig = s
	}
	ok := true
	for _, p := range pids {
		n, err := strconv.Atoi(p)
		if err != nil {
			fmt.Fprintf(stderr, "kill: %s: arguments must be process or job IDs\n", p)
			ok = false
			continue
		}
		if n == syscall.Getpid() && hc.RaiseTrap(sig) {
			continue // the script's own trap, run before its next command
		}
		if err := sendSignal(n, sig); err != nil {
			if err == syscall.ESRCH {
				fmt.Fprintf(stderr, "kill: %d: no such process\n", n)
			} else {
				fmt.Fprintf(stderr, "kill: %d: %v\n", n, err)
			}
			ok = false
		}
	}
	return ok
}

// sendSignal is kill(2), except that a signal to the shell itself goes to the
// calling thread: it has then arrived when the call returns, so that
// `kill -TERM $$; echo no` never gets to the echo.
func sendSignal(pid int, sig syscall.Signal) error {
	if pid != syscall.Getpid() {
		return syscall.Kill(pid, sig)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return unix.Tgkill(pid, unix.Gettid(), sig)
}

// parseSignal accepts a number or a name, with or without the SIG prefix and in
// either case, which is what scripts actually write.
func parseSignal(s string) (syscall.Signal, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		if n < 0 || n > 64 {
			return 0, false
		}
		return syscall.Signal(n), true
	}
	name := strings.ToUpper(strings.TrimPrefix(strings.ToUpper(s), "SIG"))
	if n, ok := signalNumbers[name]; ok {
		return syscall.Signal(n), true
	}
	return 0, false
}

// signalNumbers is the name table of Linux, which is what the target is.
var signalNumbers = map[string]int{
	"HUP": 1, "INT": 2, "QUIT": 3, "ILL": 4, "TRAP": 5, "ABRT": 6, "BUS": 7,
	"FPE": 8, "KILL": 9, "USR1": 10, "SEGV": 11, "USR2": 12, "PIPE": 13,
	"ALRM": 14, "TERM": 15, "STKFLT": 16, "CHLD": 17, "CONT": 18, "STOP": 19,
	"TSTP": 20, "TTIN": 21, "TTOU": 22, "URG": 23, "XCPU": 24, "XFSZ": 25,
	"VTALRM": 26, "PROF": 27, "WINCH": 28, "IO": 29, "PWR": 30, "SYS": 31,
}

// isFlagLike reports whether the text after the dash could be an option rather
// than a signal name. "0" and "KILL" are signals; "s" and "n" are options.
func isFlagLike(s string) bool {
	switch s {
	case "s", "n", "l", "L":
		return true
	}
	return false
}

func isNumber(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
