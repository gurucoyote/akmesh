// Package textout ends the output of a text command: a write that failed, on a
// full disk for example, must not end with status 0.
package textout

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"syscall"
)

// Finish flushes w, reports a write error the way GNU tools do and returns the
// status: code, or fail when the output is incomplete. A reader that went away
// ("seq 100 | head -1") is not worth a message, GNU tools end silently there.
func Finish(w *bufio.Writer, name string, stderr io.Writer, code, fail int) int {
	err := w.Flush()
	if err == nil {
		return code
	}
	if !errors.Is(err, syscall.EPIPE) && !errors.Is(err, io.ErrClosedPipe) {
		fmt.Fprintf(stderr, "%s: write error: %v\n", name, err)
	}
	return max(code, fail)
}
