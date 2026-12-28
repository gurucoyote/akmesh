//go:build windows

package sh

import (
	"context"
	"fmt"

	"mvdan.cc/sh/v3/interp"
)

// ulimitCall says what is missing: Windows has neither resource limits per
// process nor a umask.
func ulimitCall(ctx context.Context, args []string) ([]string, error) {
	if len(args) > 0 && (args[0] == "ulimit" || args[0] == "umask") {
		fmt.Fprintf(interp.HandlerCtx(ctx).Stderr, "%s: not supported on Windows\n", args[0])
		return []string{"false"}, nil
	}
	return args, nil
}
