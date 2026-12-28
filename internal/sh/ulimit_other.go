//go:build windows

package sh

import (
	"context"
	"fmt"
	"io"

	"mvdan.cc/sh/v3/interp"
)

// ulimitCall says what is missing: Windows has no resource limits per process.
func ulimitCall(stderr io.Writer) interp.CallHandlerFunc {
	return func(ctx context.Context, args []string) ([]string, error) {
		if len(args) > 0 && args[0] == "ulimit" {
			fmt.Fprintln(stderr, "ulimit: not supported on Windows")
			return []string{"false"}, nil
		}
		return args, nil
	}
}
