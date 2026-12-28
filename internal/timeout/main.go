// Package timeout implements timeout: run a command with a time limit.
package timeout

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"

	"github.com/gurucoyote/akmesh/internal/proc"
	"github.com/gurucoyote/akmesh/internal/shared"
	"time"
)

type timeoutOptions struct {
	signal      string
	preserve    bool
	foreground  bool
	verbose     bool
	killAfter   time.Duration
	commandArgs []string
}

func parseTimeoutOptions(args []string) (timeoutOptions, error) {
	opts := timeoutOptions{signal: "TERM"}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			opts.commandArgs = args[i+1:]
			return opts, nil
		case a == "--preserve-status":
			opts.preserve = true
		case a == "-p":
			opts.preserve = true
		case a == "--foreground" || a == "-f":
			opts.foreground = true
		case a == "-v" || a == "--verbose":
			opts.verbose = true
		case a == "-s" || a == "--signal":
			if i+1 >= len(args) {
				return opts, errors.New("option '--signal' requires an argument")
			}
			i++
			opts.signal = args[i]
		case strings.HasPrefix(a, "--signal="):
			opts.signal = strings.TrimPrefix(a, "--signal=")
		case strings.HasPrefix(a, "-s") && len(a) > 2:
			opts.signal = a[2:]
		case a == "-k" || a == "--kill-after":
			if i+1 >= len(args) {
				return opts, errors.New("option '--kill-after' requires an argument")
			}
			i++
			d, err := parseDuration(args[i])
			if err != nil {
				return opts, err
			}
			opts.killAfter = d
		case strings.HasPrefix(a, "--kill-after="):
			d, err := parseDuration(strings.TrimPrefix(a, "--kill-after="))
			if err != nil {
				return opts, err
			}
			opts.killAfter = d
		case strings.HasPrefix(a, "-k") && len(a) > 2:
			d, err := parseDuration(a[2:])
			if err != nil {
				return opts, err
			}
			opts.killAfter = d
		case strings.HasPrefix(a, "-") && len(a) > 1:
			return opts, fmt.Errorf("unrecognized option %q", a)
		default:
			opts.commandArgs = args[i:]
			return opts, nil
		}
	}
	return opts, errors.New("missing operand")
}

// Run implements timeout [OPTION] DURATION COMMAND [ARG...].
// Exit codes follow GNU, measured in a Debian container: 124 on expiry, 137
// when it took SIGKILL, the command's own status with --preserve-status, and
// 125 when timeout itself fails.
func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	opts, err := parseTimeoutOptions(args)
	if err != nil {
		fmt.Fprintf(stderr, "timeout: %v\nTry 'timeout --help' for more information.\n", err)
		return 125
	}
	if len(opts.commandArgs) < 2 {
		fmt.Fprintln(stderr, "usage: timeout [OPTION] DURATION COMMAND [ARG...]")
		return 125
	}
	dur, err := parseDuration(opts.commandArgs[0])
	if err != nil {
		fmt.Fprintf(stderr, "timeout: %v\n", err)
		return 125
	}
	sigName, err := proc.NormaliseSignal(opts.signal)
	if err != nil {
		fmt.Fprintf(stderr, "timeout: %v\n", err)
		return 125
	}
	cmd := exec.Command(opts.commandArgs[1], opts.commandArgs[2:]...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	target := func(pid int) int { return pid }
	if !opts.foreground {
		target = ownGroup(cmd)
	}
	// Ending timeout ends the command, or it would run on without a limit.
	received := make(chan os.Signal, 4)
	for _, sig := range forwarded {
		if !signal.Ignored(sig) { // nohup
			signal.Notify(received, sig)
		}
	}
	defer signal.Stop(received)
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "timeout: %v\n", err)
		return shared.ChildStatus(err)
	}
	send := func(name string) {
		if opts.verbose {
			fmt.Fprintf(stderr, "timeout: sending signal %s to command %q\n", name, opts.commandArgs[1])
		}
		_ = proc.SignalProcess(target(cmd.Process.Pid), name)
		if name != "KILL" && len(forwarded) > 0 {
			_ = proc.SignalProcess(target(cmd.Process.Pid), "CONT") // a stopped one would never see it
		}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var expired, kill <-chan time.Time // a duration of 0 never expires
	if dur > 0 {
		expired = time.After(dur)
	}
	timedOut, killed := false, false
	stop := func(name string) {
		send(name)
		if opts.killAfter > 0 && kill == nil {
			kill = time.After(opts.killAfter)
		}
	}
	for {
		select {
		case err := <-done:
			if !timedOut || opts.preserve {
				return shared.ChildStatus(err)
			}
			// GNU exits 137 when it killed with KILL and 124 for every other
			// signal. The name the caller asked for decides, not the platform's
			// mapping: on Windows TERM is an end as well, but a plain timeout is
			// still 124 there.
			requested := strings.ToUpper(strings.TrimPrefix(opts.signal, "SIG"))
			if killed || requested == "KILL" || requested == "9" {
				return 137
			}
			return 124
		case <-expired:
			timedOut = true
			stop(sigName)
		case sig := <-received:
			stop(signalName(sig))
		case <-kill:
			killed = true
			send("KILL")
		}
	}
}

// parseDuration accepts GNU's seconds with an optional suffix (30, 0.2, 2m, 1d)
// and Go durations (1m30s). Too long is as long as possible, as in GNU.
func parseDuration(s string) (time.Duration, error) {
	if d, err := time.ParseDuration(s); err == nil && d >= 0 {
		return d, nil
	}
	number, unit := s, time.Second
	if s != "" {
		if u, ok := map[byte]time.Duration{'s': time.Second, 'm': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}[s[len(s)-1]]; ok {
			number, unit = s[:len(s)-1], u
		}
	}
	n, err := strconv.ParseFloat(number, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) || !(n >= 0) {
		return 0, fmt.Errorf("invalid time interval %q", s)
	}
	if n *= float64(unit); n >= math.MaxInt64 {
		return math.MaxInt64, nil
	}
	return time.Duration(math.Ceil(n)), nil
}
