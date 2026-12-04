//go:build windows

package sh

import (
	"io"

	"mvdan.cc/sh/v3/interp"
)

// jobControlOptions is empty on Windows: there are no POSIX process groups and
// no terminal handover in the sense a shell needs (acmesh-1255).
func jobControlOptions(stdin io.Reader, stderr io.Writer) []interp.RunnerOption { return nil }
