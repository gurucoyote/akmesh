//go:build windows

package sh

import (
	"context"
	"fmt"
	"io"
	"strings"

	"mvdan.cc/sh/v3/interp"
)

// killCall answers kill on Windows. Since 3.15 mvdan has a kill builtin, but it
// only knows job specs (%1) and cancels the goroutine behind them; that part is
// platform independent, so it stays with the builtin. There are no POSIX signals
// for a process id here: saying so is better than pretending to have killed
// something (acmesh-21i6).
func killCall(stderr io.Writer) interp.CallHandlerFunc {
	return func(ctx context.Context, args []string) ([]string, error) {
		if len(args) == 0 || args[0] != "kill" {
			return args, nil
		}
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "%") {
				return args, nil // the builtin holds the job list
			}
		}
		if len(args) > 1 && (args[1] == "-l" || args[1] == "-L") {
			return args, nil // listing signal names needs no kernel
		}
		fmt.Fprintln(stderr, "kill: not supported on Windows (no POSIX signals)")
		return []string{"false"}, nil
	}
}
